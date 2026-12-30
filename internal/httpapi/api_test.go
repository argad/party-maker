package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/argad/party-maker/internal/proto"
	"github.com/argad/party-maker/internal/room"
)

// Сквозной тест: настоящий HTTP, настоящий пак, настоящие сокеты. Он ловит
// то, чего не видят тесты автомата, — склейку транспорта с игрой.

const packPath = "../../docs/test.siq"

type env struct {
	t      *testing.T
	srv    *httptest.Server
	client *http.Client
	code   string
	token  string
}

func newEnv(t *testing.T) *env {
	t.Helper()

	if _, err := os.Stat(packPath); err != nil {
		t.Skipf("нет фикстуры %s, тест пропущен", packPath)
	}

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	reg := room.NewRegistry(t.TempDir(), 0, log)
	opts := Options{MaxPackBytes: 1 << 30}
	srv := httptest.NewServer(New(reg, opts, log).Routes())
	t.Cleanup(func() {
		srv.Close()
		reg.CloseAll(proto.ReasonShutdown)
	})

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("cookiejar: %v", err)
	}
	e := &env{t: t, srv: srv, client: &http.Client{Jar: jar, Timeout: 60 * time.Second}}

	var created struct {
		Code       string `json:"code"`
		OwnerToken string `json:"ownerToken"`
		JoinURL    string `json:"joinUrl"`
	}
	e.postJSON("/api/rooms", nil, &created)
	if created.Code == "" || created.OwnerToken == "" {
		t.Fatalf("комната создана без кода или токена: %+v", created)
	}
	if !strings.HasSuffix(created.JoinURL, "/r/"+created.Code) {
		t.Errorf("ссылка на вход = %q, ожидался хвост /r/%s", created.JoinURL, created.Code)
	}
	e.code, e.token = created.Code, created.OwnerToken
	return e
}

func (e *env) postJSON(path string, body io.Reader, out any) {
	e.t.Helper()

	req, err := http.NewRequest(http.MethodPost, e.srv.URL+path, body)
	if err != nil {
		e.t.Fatalf("запрос %s: %v", path, err)
	}
	resp, err := e.client.Do(req)
	if err != nil {
		e.t.Fatalf("POST %s: %v", path, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		data, _ := io.ReadAll(resp.Body)
		e.t.Fatalf("POST %s: статус %d, тело %s", path, resp.StatusCode, data)
	}
	if out != nil {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			e.t.Fatalf("разбор ответа %s: %v", path, err)
		}
	}
}

// uploadPack льёт .siq сырым телом — так же, как это будет делать браузер.
func (e *env) uploadPack() map[string]any {
	e.t.Helper()

	f, err := os.Open(packPath)
	if err != nil {
		e.t.Fatalf("открыть пак: %v", err)
	}
	defer f.Close()

	out := map[string]any{}
	e.postJSON("/api/rooms/"+e.code+"/pack", f, &out)
	return out
}

// conn — клиент игры поверх websocket.
type conn struct {
	t    *testing.T
	ws   *websocket.Conn
	ctx  context.Context
	self proto.Welcome
}

func (e *env) dial(join proto.Command) *conn {
	e.t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	e.t.Cleanup(cancel)

	url := "ws" + strings.TrimPrefix(e.srv.URL, "http") + "/ws?room=" + e.code
	c, _, err := websocket.Dial(ctx, url, nil)
	if err != nil {
		e.t.Fatalf("dial: %v", err)
	}
	e.t.Cleanup(func() { c.CloseNow() })

	k := &conn{t: e.t, ws: c, ctx: ctx}
	k.send(join)

	msg := k.next()
	if msg.T != proto.MsgWelcome {
		e.t.Fatalf("первое сообщение = %s (%+v), ожидалось %s", msg.T, msg.Error, proto.MsgWelcome)
	}
	k.self = *msg.Welcome
	return k
}

func (k *conn) send(cmd proto.Command) {
	k.t.Helper()
	body, err := json.Marshal(cmd)
	if err != nil {
		k.t.Fatalf("сериализация команды: %v", err)
	}
	if err := k.ws.Write(k.ctx, websocket.MessageText, body); err != nil {
		k.t.Fatalf("отправка %s: %v", cmd.T, err)
	}
}

func (k *conn) next() proto.ServerMsg {
	k.t.Helper()
	_, data, err := k.ws.Read(k.ctx)
	if err != nil {
		k.t.Fatalf("чтение: %v", err)
	}
	var msg proto.ServerMsg
	if err := json.Unmarshal(data, &msg); err != nil {
		k.t.Fatalf("разбор сообщения: %v", err)
	}
	return msg
}

// waitState читает до состояния, удовлетворяющего условию.
func (k *conn) waitState(what string, ok func(*proto.State) bool) *proto.State {
	k.t.Helper()
	for i := 0; i < 200; i++ {
		msg := k.next()
		if msg.T == proto.MsgState && ok(msg.State) {
			return msg.State
		}
		if msg.T == proto.MsgError {
			k.t.Fatalf("ошибка от сервера, пока ждали %s: %s (%s)", what, msg.Error.Message, msg.Error.Code)
		}
	}
	k.t.Fatalf("не дождались состояния: %s", what)
	return nil
}

func TestUploadPackOpensLobby(t *testing.T) {
	e := newEnv(t)
	out := e.uploadPack()

	if got := out["questions"]; got != float64(144) {
		t.Errorf("вопросов = %v, ожидалось 144", got)
	}
	if got := out["rounds"]; got != float64(4) {
		t.Errorf("обычных раундов = %v, ожидалось 4", got)
	}
	if out["hasFinal"] != true {
		t.Error("финал отсутствует в отчёте")
	}

	screen := e.dial(proto.Command{T: proto.CmdJoin, Token: e.token, Role: proto.RoleScreen})
	st := screen.waitState("лобби", func(s *proto.State) bool { return s.Phase == proto.PhaseLobby })
	if st.Pack == nil || st.Pack.Questions != 144 || !st.Pack.HasFinal {
		t.Errorf("в состоянии нет пака или неверное число вопросов: %+v", st.Pack)
	}
}

func TestPackUploadRequiresOwner(t *testing.T) {
	e := newEnv(t)

	// Клиент без cookie владельца — посторонний.
	bare := &http.Client{Timeout: 30 * time.Second}
	req, err := http.NewRequest(http.MethodPost, e.srv.URL+"/api/rooms/"+e.code+"/pack", bytes.NewReader([]byte("x")))
	if err != nil {
		t.Fatalf("запрос: %v", err)
	}
	resp, err := bare.Do(req)
	if err != nil {
		t.Fatalf("POST: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("статус = %d, ожидался %d", resp.StatusCode, http.StatusForbidden)
	}
}

// Медиа отдаётся только экрану: у телефонов нет cookie владельца комнаты.
func TestMediaOnlyForOwner(t *testing.T) {
	e := newEnv(t)
	e.uploadPack()

	url := e.srv.URL + "/media/" + e.code + "/m1"

	resp, err := e.client.Get(url)
	if err != nil {
		t.Fatalf("GET media: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("экран получил статус %d, ожидался 200", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "image/") {
		t.Errorf("Content-Type = %q, ожидался image/*", ct)
	}
	// Без Range видео на экране не перематывается.
	if ar := resp.Header.Get("Accept-Ranges"); ar != "bytes" {
		t.Errorf("Accept-Ranges = %q, ожидался bytes", ar)
	}

	bare := &http.Client{Timeout: 30 * time.Second}
	resp2, err := bare.Get(url)
	if err != nil {
		t.Fatalf("GET media без cookie: %v", err)
	}
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusForbidden {
		t.Errorf("посторонний получил статус %d, ожидался 403", resp2.StatusCode)
	}
}

func TestRoomQR(t *testing.T) {
	e := newEnv(t)

	resp, err := e.client.Get(e.srv.URL + "/api/rooms/" + e.code + "/qr.png")
	if err != nil {
		t.Fatalf("GET qr: %v", err)
	}
	defer resp.Body.Close()

	data, _ := io.ReadAll(resp.Body)
	if !bytes.HasPrefix(data, []byte("\x89PNG")) {
		t.Fatalf("ответ не PNG, первые байты: %q", data[:min(8, len(data))])
	}
}

// Полная партия одного вопроса: выбор, кнопка, ответ, голосование, очки.
func TestPlayOneQuestion(t *testing.T) {
	e := newEnv(t)
	e.uploadPack()

	screen := e.dial(proto.Command{T: proto.CmdJoin, Token: e.token, Role: proto.RoleScreen})

	s := proto.DefaultSettings()
	s.ReadMS = 0 // кнопка открывается сразу после выбора
	s.BuzzMS = 60_000
	s.AnswerMS = 60_000
	s.VoteMS = 60_000
	screen.send(proto.Command{T: proto.CmdSettings, Settings: &s})

	alice := e.dial(proto.Command{T: proto.CmdJoin, Name: "Алиса", Role: proto.RolePlayer})
	bob := e.dial(proto.Command{T: proto.CmdJoin, Name: "Боб", Role: proto.RolePlayer})

	screen.waitState("оба игрока в лобби", func(s *proto.State) bool { return len(s.Players) == 2 })
	screen.send(proto.Command{T: proto.CmdStart})

	st := screen.waitState("игра началась", func(s *proto.State) bool {
		return s.Phase == proto.PhasePick && s.TurnPlayerID != ""
	})

	// Ход достаётся по жребию — выбирает тот, кому он выпал.
	picker, other := alice, bob
	if st.TurnPlayerID == bob.self.PlayerID {
		picker, other = bob, alice
	}
	screen.send(proto.Command{T: proto.CmdPick, ThemeIdx: 0, QuestionIdx: 0})

	st = screen.waitState("кнопка открыта", func(s *proto.State) bool {
		return s.Phase == proto.PhaseBuzzOpen
	})
	price := st.Current.Price

	picker.send(proto.Command{T: proto.CmdBuzz})
	screen.waitState("кнопка выиграна", func(s *proto.State) bool {
		return s.Phase == proto.PhaseAnswering && s.Current.AnswererID == picker.self.PlayerID
	})

	// Правильный ответ на этот вопрос в docs/test.siq — «ArtMoney».
	// Шлём его в нижнем регистре: регистр — единственное, чему разрешено
	// не совпадать.
	picker.send(proto.Command{T: proto.CmdAnswer, Text: "artmoney"})

	st = screen.waitState("ответ раскрыт", func(s *proto.State) bool {
		return s.Phase == proto.PhaseReveal
	})
	if st.Current.Verdict != proto.VerdictCorrect {
		t.Errorf("вердикт = %q, ожидался %q", st.Current.Verdict, proto.VerdictCorrect)
	}
	_ = other
	for _, p := range st.Players {
		want := 0
		if p.ID == picker.self.PlayerID {
			want = price
		}
		if p.Score != want {
			t.Errorf("баланс %s = %d, ожидался %d", p.Name, p.Score, want)
		}
	}

	// Экран видит правильный ответ только сейчас, в фазе раскрытия.
	if len(st.Current.Answers) == 0 {
		t.Error("экран не получил правильный ответ в фазе раскрытия")
	}
}

// Игрок не должен получить правильный ответ, пока тот не раскрыт, — проверяем
// на том, что реально приходит в сокет.
func TestPlayerSocketNeverCarriesAnswer(t *testing.T) {
	e := newEnv(t)
	e.uploadPack()

	screen := e.dial(proto.Command{T: proto.CmdJoin, Token: e.token, Role: proto.RoleScreen})
	s := proto.DefaultSettings()
	s.ReadMS = 0
	s.BuzzMS = 60_000
	screen.send(proto.Command{T: proto.CmdSettings, Settings: &s})

	alice := e.dial(proto.Command{T: proto.CmdJoin, Name: "Алиса", Role: proto.RolePlayer})
	screen.waitState("игрок в лобби", func(s *proto.State) bool { return len(s.Players) == 1 })
	screen.send(proto.Command{T: proto.CmdStart})
	screen.waitState("игра началась", func(s *proto.State) bool { return s.Phase == proto.PhasePick })

	screen.send(proto.Command{T: proto.CmdPick, ThemeIdx: 0, QuestionIdx: 0})
	st := alice.waitState("кнопка открыта", func(s *proto.State) bool {
		return s.Phase == proto.PhaseBuzzOpen
	})

	if len(st.Current.Answers) != 0 {
		t.Errorf("игрок получил ответы: %v", st.Current.Answers)
	}
	if len(st.Current.Reveal) != 0 {
		t.Errorf("игрок получил содержимое раскрытия: %+v", st.Current.Reveal)
	}
	for _, a := range st.Current.Scenario {
		if a.Src != "" {
			t.Errorf("игрок получил ссылку на медиа: %q", a.Src)
		}
	}
}
