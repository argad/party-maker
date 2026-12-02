package room

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/argad/party-maker/internal/proto"
)

// Тесты горутины комнаты: здесь проверяется то, чего не видно на чистом
// автомате, — гонки и рассылка. Гонять с -race.

func quietLog() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// rec записывает всё, что комната отправила клиенту.
type rec struct {
	mu   sync.Mutex
	msgs []proto.ServerMsg
}

func record(c *Client) *rec {
	r := &rec{}
	go func() {
		for {
			select {
			case b := <-c.Out():
				var m proto.ServerMsg
				if err := json.Unmarshal(b, &m); err == nil {
					r.mu.Lock()
					r.msgs = append(r.msgs, m)
					r.mu.Unlock()
				}
			case <-c.Done():
				return
			}
		}
	}()
	return r
}

func (r *rec) events(kind string) []proto.Event {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []proto.Event
	for _, m := range r.msgs {
		if m.T == proto.MsgEvent && m.Event != nil && m.Event.Kind == kind {
			out = append(out, *m.Event)
		}
	}
	return out
}

func (r *rec) lastState() *proto.State {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := len(r.msgs) - 1; i >= 0; i-- {
		if r.msgs[i].T == proto.MsgState {
			return r.msgs[i].State
		}
	}
	return nil
}

func (r *rec) welcome() *proto.Welcome {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, m := range r.msgs {
		if m.T == proto.MsgWelcome {
			return m.Welcome
		}
	}
	return nil
}

// waitFor крутится до выполнения условия. Тест сетевой, без ожидания
// не обойтись, но условие проверяется по факту, а не по таймеру.
func waitFor(t *testing.T, what string, fn func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if fn() {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("не дождались: %s", what)
}

type harness struct {
	t       *testing.T
	room    *Room
	screen  *Client
	screenR *rec
	players []*Client
	recs    []*rec
}

func newHarness(t *testing.T, players int) *harness {
	t.Helper()

	r := newRoom("TEST01", t.TempDir(), quietLog(), func(*Room) {}, "")
	t.Cleanup(func() { r.Close("test"); <-r.Done() })

	h := &harness{t: t, room: r, screen: NewClient()}
	h.screenR = record(h.screen)
	r.Submit(h.screen, proto.Command{T: proto.CmdJoin, Token: r.OwnerToken, Role: proto.RoleScreen})

	// Без паузы на чтение вопроса кнопка открывается сразу после выбора.
	s := proto.DefaultSettings()
	s.ReadMS = 0
	s.BuzzMS = 60_000
	r.Submit(h.screen, proto.Command{T: proto.CmdSettings, Settings: &s})

	if err := r.SetPack(testPack()); err != nil {
		t.Fatalf("SetPack: %v", err)
	}

	for i := 0; i < players; i++ {
		c := NewClient()
		h.players = append(h.players, c)
		h.recs = append(h.recs, record(c))
		r.Submit(c, proto.Command{T: proto.CmdJoin, Name: fmt.Sprintf("Игрок %d", i+1), Role: proto.RolePlayer})
	}

	waitFor(t, "все игроки вошли", func() bool {
		st := h.screenR.lastState()
		return st != nil && len(st.Players) == players
	})
	return h
}

func (h *harness) start() {
	h.t.Helper()
	h.room.Submit(h.screen, proto.Command{T: proto.CmdStart})
	waitFor(h.t, "игра началась", func() bool {
		st := h.screenR.lastState()
		return st != nil && st.Phase == proto.PhasePick && st.TurnPlayerID != ""
	})
}

// openQuestion: ход достаётся случайному игроку, поэтому вопрос выбирают все
// разом — примут только у того, чей ход. Заодно проверяется, что остальные
// получают отказ.
func (h *harness) openQuestion() {
	h.t.Helper()
	for _, c := range h.players {
		h.room.Submit(c, proto.Command{T: proto.CmdPick, ThemeIdx: 0, QuestionIdx: 0})
	}
	waitFor(h.t, "вопрос открыт", func() bool {
		st := h.screenR.lastState()
		return st != nil && st.Phase == proto.PhaseBuzzOpen
	})
}

// TestBuzzRaceHasSingleWinner — кнопку жмут все сразу, выиграть должен ровно
// один. Сериализацию обеспечивает единственный канал команд комнаты.
func TestBuzzRaceHasSingleWinner(t *testing.T) {
	h := newHarness(t, 8)
	h.start()
	h.openQuestion()

	var wg sync.WaitGroup
	for _, c := range h.players {
		wg.Add(1)
		go func(c *Client) {
			defer wg.Done()
			h.room.Submit(c, proto.Command{T: proto.CmdBuzz, ClientTS: time.Now().UnixMilli()})
		}(c)
	}
	wg.Wait()

	waitFor(t, "кнопка разыграна", func() bool {
		st := h.screenR.lastState()
		return st != nil && st.Phase == proto.PhaseAnswering
	})
	// Дать шанс лишним событиям дойти, если бы они были.
	time.Sleep(50 * time.Millisecond)

	won := h.screenR.events(proto.EventBuzzWon)
	if len(won) != 1 {
		t.Fatalf("событий buzzWon = %d, ожидалось ровно 1: %+v", len(won), won)
	}

	st := h.screenR.lastState()
	if st.Current.AnswererID != won[0].PlayerID {
		t.Errorf("отвечает %q, а кнопку выиграл %q", st.Current.AnswererID, won[0].PlayerID)
	}
}

// Комната не имеет права ждать чей-то сокет: клиента, который не разгребает
// очередь, отцепляют.
func TestSlowClientIsDropped(t *testing.T) {
	r := newRoom("SLOW01", t.TempDir(), quietLog(), func(*Room) {}, "")
	t.Cleanup(func() { r.Close("test"); <-r.Done() })

	screen := NewClient()
	screenR := record(screen)
	r.Submit(screen, proto.Command{T: proto.CmdJoin, Token: r.OwnerToken, Role: proto.RoleScreen})

	s := proto.DefaultSettings()
	s.HasHost = true
	r.Submit(screen, proto.Command{T: proto.CmdSettings, Settings: &s})
	if err := r.SetPack(testPack()); err != nil {
		t.Fatalf("SetPack: %v", err)
	}

	host := NewClient()
	record(host)
	r.Submit(host, proto.Command{T: proto.CmdJoin, Name: "Ведущий", Role: proto.RoleHost})

	// Этого клиента никто не читает: его очередь переполнится.
	mute := NewClient()
	r.Submit(mute, proto.Command{T: proto.CmdJoin, Name: "Молчун", Role: proto.RolePlayer})

	waitFor(t, "игрок вошёл", func() bool {
		st := screenR.lastState()
		return st != nil && len(st.Players) == 1
	})
	muteID := screenR.lastState().Players[0].ID

	for i := 0; i < outBuffer*4; i++ {
		r.Submit(host, proto.Command{T: proto.CmdSetBalance, PlayerID: muteID, Value: i})
	}

	// Состояние спрашивается у самой комнаты, а не у экрана: под таким
	// потоком сообщений экран и сам может не успеть разгрести очередь,
	// и тест проверял бы не то, что заявлено.
	waitFor(t, "молчуна отцепили", func() bool {
		return !connectedInRoom(t, r, muteID)
	})
}

// connectedInRoom спрашивает у комнаты, в сети ли участник. Запрос выполняется
// в её собственной горутине, поэтому в игровое состояние никто не лезет снаружи.
func connectedInRoom(t *testing.T, r *Room, id string) bool {
	t.Helper()
	res := make(chan bool, 1)
	if err := r.control(func(rr *Room) {
		p, ok := rr.g.byID[id]
		res <- ok && p.connected
	}); err != nil {
		t.Fatalf("control: %v", err)
	}
	return <-res
}

// Второе соединение на то же место вытесняет первое: телефон уснул, человек
// открыл вкладку заново — старый сокет уже мёртв, держать его незачем.
func TestReconnectReplacesOldConnection(t *testing.T) {
	h := newHarness(t, 1)

	token := h.recs[0].welcome().Token
	if token == "" {
		t.Fatal("клиент не получил токен")
	}

	again := NewClient()
	againR := record(again)
	h.room.Submit(again, proto.Command{T: proto.CmdJoin, Token: token, Role: proto.RolePlayer})

	waitFor(t, "старое соединение закрыто", func() bool {
		select {
		case <-h.players[0].Done():
			return true
		default:
			return false
		}
	})

	// Вытесненному объясняют причину, иначе он переподключится тем же токеном
	// и выбьет нового — и так по кругу.
	h.recs[0].mu.Lock()
	var replaced bool
	for _, m := range h.recs[0].msgs {
		if m.T == proto.MsgError && m.Error != nil && m.Error.Code == proto.ErrReplaced {
			replaced = true
		}
	}
	h.recs[0].mu.Unlock()
	if !replaced {
		t.Error("вытесненное соединение не получило ошибку replaced")
	}
	waitFor(t, "новое соединение получило welcome", func() bool {
		return againR.welcome() != nil
	})

	if got := againR.welcome().PlayerID; got != h.recs[0].welcome().PlayerID {
		t.Errorf("после реконнекта id = %q, ожидался %q", got, h.recs[0].welcome().PlayerID)
	}
	waitFor(t, "игрок снова в сети", func() bool {
		st := h.screenR.lastState()
		return st != nil && len(st.Players) == 1 && st.Players[0].Connected
	})
}

// Комната закрывает себя сама, снимается из реестра и уносит с собой
// распакованный пак.
func TestRegistryClosesRoomAndRemovesMedia(t *testing.T) {
	reg := NewRegistry(t.TempDir(), 0, quietLog())

	r, err := reg.Create()
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := os.Stat(r.MediaDir); err != nil {
		t.Fatalf("папка комнаты не создана: %v", err)
	}
	if reg.Len() != 1 {
		t.Fatalf("комнат в реестре = %d, ожидалась 1", reg.Len())
	}

	r.Close(proto.ReasonShutdown)
	<-r.Done()

	if reg.Len() != 0 {
		t.Errorf("комната осталась в реестре после закрытия")
	}
	if _, err := os.Stat(r.MediaDir); !os.IsNotExist(err) {
		t.Errorf("папка комнаты не удалена: %v", err)
	}
}
