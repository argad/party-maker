package room

import (
	"fmt"
	"math/rand"
	"testing"
	"time"

	"github.com/argad/party-maker/internal/proto"
	"github.com/argad/party-maker/internal/siq"
)

// Автомат тестируется напрямую, без горутины и без сети: время сюда приходит
// параметром, поэтому ни один тест не спит и не зависит от планировщика.

func testPack() *siq.Pack {
	q := func(price int, text string) siq.Question {
		return siq.Question{
			Price:    price,
			Scenario: []siq.Atom{{Kind: siq.AtomText, Text: text}},
			Reveal:   []siq.Atom{{Kind: siq.AtomImage, MediaID: "m1"}},
			Answers:  []string{"ответ " + text},
		}
	}
	return &siq.Pack{
		Name: "Тестовый пак",
		Rounds: []siq.Round{{
			Name: "Раунд 1",
			Themes: []siq.Theme{
				{Name: "Тема A", Questions: []siq.Question{q(100, "a1"), q(200, "a2")}},
				{Name: "Тема B", Questions: []siq.Question{q(100, "b1"), q(200, "b2")}},
			},
		}},
		Media: map[string]*siq.Media{"m1": {ID: "m1", Kind: siq.AtomImage}},
	}
}

// testPack2 — пак из двух раундов, чтобы проверить переход между ними
// и финал.
func testPack2() *siq.Pack {
	q := func(price int, name string) siq.Question {
		return siq.Question{
			Price:    price,
			Scenario: []siq.Atom{{Kind: siq.AtomText, Text: name}},
			Answers:  []string{"ответ " + name},
		}
	}
	return &siq.Pack{
		Name: "Два раунда",
		Rounds: []siq.Round{
			{Name: "Раунд 1", Themes: []siq.Theme{
				{Name: "Тема 1", Questions: []siq.Question{q(100, "r1a"), q(200, "r1b")}},
			}},
			{Name: "Раунд 2", Themes: []siq.Theme{
				{Name: "Тема 2", Questions: []siq.Question{q(300, "r2a"), q(400, "r2b")}},
			}},
		},
		Media: map[string]*siq.Media{},
	}
}

type fixture struct {
	t       *testing.T
	g       *game
	screen  *participant
	host    *participant
	players []*participant
	now     time.Time
}

func TestPlayersPassQuestion(t *testing.T) {
	f := newFixture(t, 2, true)
	f.start()
	f.do(f.screen, proto.Command{T: proto.CmdPick})
	pass := proto.Command{T: proto.CmdPass}
	f.refuse(f.players[0], pass)
	f.expire()
	deadline := f.g.deadline
	f.refuse(f.host, pass)
	f.do(f.players[0], pass)
	f.wantPhase(proto.PhaseBuzzOpen)
	f.refuse(f.players[0], proto.Command{T: proto.CmdBuzz})
	if f.g.deadline != deadline {
		t.Fatal("первый пас изменил таймер")
	}
	f.do(f.players[1], pass)
	f.wantPhase(proto.PhaseReveal)
	if cur := projected(t, f, proto.RolePlayer).Current; len(cur.Answers) == 0 || cur.Answers[0] != "ответ a1" {
		t.Fatal("после общего паса игроки должны увидеть правильный ответ")
	}
	f.expire()
	f.wantPhase(proto.PhasePick)
}

func TestMusicQuestionAndAnswerAfterAllPass(t *testing.T) {
	for _, kind := range []siq.AtomKind{siq.AtomAudio, siq.AtomVideo} {
		t.Run(string(kind), func(t *testing.T) {
			pack := testPack()
			q := &pack.Rounds[0].Themes[0].Questions[0]
			q.Scenario = append(q.Scenario, siq.Atom{Kind: siq.AtomAudio, MediaID: "m2"})
			q.Reveal = []siq.Atom{{Kind: kind, MediaID: "m3"}}
			f := newFixtureWith(t, 2, false, pack)
			f.g.settings.ReadMS = 0
			f.start()
			f.do(f.screen, proto.Command{T: proto.CmdPick})
			f.advance(3 * time.Minute)
			f.wantPhase(proto.PhaseQuestionShown)
			if !f.g.deadline.IsZero() || projected(t, f, proto.RolePlayer).Current.PlaybackID != 0 {
				t.Fatal("при прослушивании таймер выключен, номер записи доступен только экрану")
			}
			track := proto.Command{T: proto.CmdMediaDone, PlaybackID: projected(t, f, proto.RoleScreen).Current.PlaybackID}
			f.refuse(f.players[0], proto.Command{T: proto.CmdBuzz})
			f.refuse(f.players[1], proto.Command{T: proto.CmdPass})
			f.refuse(f.players[0], track)
			f.do(f.screen, track)
			f.wantPhase(proto.PhaseBuzzOpen)
			if f.g.remainingMS(f.now) != f.g.settings.BuzzMS {
				t.Fatal("после трека игрокам нужно полное время на кнопку")
			}
			for _, p := range f.players {
				f.do(p, proto.Command{T: proto.CmdPass})
			}
			f.wantPhase(proto.PhaseReveal)
			f.expire()
			f.wantPhase(proto.PhaseReveal)
			f.refuse(f.screen, track)
			f.do(f.screen, proto.Command{T: proto.CmdMediaDone, PlaybackID: f.g.cur.playbackID})
			f.wantPhase(proto.PhasePick)
		})
	}
}

func TestMusicReadTimerOverride(t *testing.T) {
	pack := testPack()
	pack.Rounds[0].Themes[0].Questions[0].Scenario = []siq.Atom{{Kind: siq.AtomAudio, MediaID: "m2"}}
	f := newFixtureWith(t, 1, true, pack)
	ms := 15000
	f.g.settings.MusicReadMS = &ms
	f.start()
	f.do(f.screen, proto.Command{T: proto.CmdPick})
	f.wantPhase(proto.PhaseQuestionShown)
	if f.g.remainingMS(f.now) != ms || f.g.cur.playbackID != 0 {
		t.Fatal("явная настройка времени для музыки должна включать таймер")
	}
	f.expire()
	f.wantPhase(proto.PhaseBuzzOpen)
}

func TestScreenSkipsQuestion(t *testing.T) {
	f := newFixture(t, 1, true)
	f.start()
	f.do(f.screen, proto.Command{T: proto.CmdPick})
	skip := proto.Command{T: proto.CmdSkip}
	f.refuse(f.host, skip)
	f.refuse(f.players[0], skip)
	f.do(f.screen, skip)
	f.wantPhase(proto.PhasePick)
	if f.g.cur != nil || !f.g.deadline.IsZero() || !f.g.taken[0][0] {
		t.Fatal("пропуск должен закрыть вопрос и остановить его таймер")
	}
	f.refuse(f.screen, skip)
}

func newFixture(t *testing.T, players int, hasHost bool) *fixture {
	t.Helper()
	return newFixtureWith(t, players, hasHost, testPack())
}

func newFixtureWith(t *testing.T, players int, hasHost bool, pack *siq.Pack) *fixture {
	t.Helper()

	base := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	f := &fixture{
		t:   t,
		now: base,
		g:   newGame("TEST01", "owner-token", rand.New(rand.NewSource(1)), base),
	}

	f.screen = f.mustJoin("owner-token", "", proto.RoleScreen)

	s := proto.DefaultSettings()
	s.HasHost = hasHost
	f.g.settings = s.Normalize()

	if e := f.g.setPack(pack); e != nil {
		t.Fatalf("setPack: %s", e.Message)
	}
	if hasHost {
		f.host = f.mustJoin("", "Ведущий", proto.RoleHost)
	}
	for i := 0; i < players; i++ {
		f.players = append(f.players, f.mustJoin("", fmt.Sprintf("Игрок %d", i+1), proto.RolePlayer))
	}
	return f
}

func (f *fixture) mustJoin(token, name string, role proto.Role) *participant {
	f.t.Helper()
	p, err := f.g.join(token, name, role, f.now)
	if err != nil {
		f.t.Fatalf("join(%s, %q): %s", role, name, err.Message)
	}
	return p
}

// start запускает игру и отдаёт ход первому игроку, чтобы тесты не зависели
// от жребия.
func (f *fixture) start() {
	f.t.Helper()
	f.do(f.screen, proto.Command{T: proto.CmdStart})
	f.g.turnID = f.players[0].id
}

func (f *fixture) do(p *participant, c proto.Command) {
	f.t.Helper()
	if err := f.g.command(p, c, f.now); err != nil {
		f.t.Fatalf("команда %s от %s: %s", c.T, p.name, err.Message)
	}
}

func (f *fixture) refuse(p *participant, c proto.Command) *proto.Error {
	f.t.Helper()
	err := f.g.command(p, c, f.now)
	if err == nil {
		f.t.Fatalf("команда %s от %s принята, ожидался отказ", c.T, p.name)
	}
	return err
}

// advance двигает время и будит автомат.
func (f *fixture) advance(d time.Duration) {
	f.now = f.now.Add(d)
	f.g.timeout(f.now)
}

// expire перематывает время ровно до конца текущей фазы.
func (f *fixture) expire() {
	f.t.Helper()
	if f.g.deadline.IsZero() {
		f.t.Fatal("у текущей фазы нет дедлайна")
	}
	f.advance(f.g.deadline.Sub(f.now))
}

func (f *fixture) wantPhase(want proto.Phase) {
	f.t.Helper()
	if f.g.phase != want {
		f.t.Fatalf("фаза = %s, ожидалась %s", f.g.phase, want)
	}
}

// playQuestion играет вопрос целиком: первый игрок выбирает его, берёт кнопку,
// отвечает верно и доводит дело до конца показа ответа.
func (f *fixture) playQuestion(themeIdx, questionIdx int, answer string) {
	f.t.Helper()

	// Ход держим за первым игроком, чтобы тест не зависел от жребия.
	f.g.turnID = f.players[0].id
	f.do(f.screen, proto.Command{T: proto.CmdPick, ThemeIdx: themeIdx, QuestionIdx: questionIdx})
	if f.g.phase == proto.PhaseQuestionShown {
		f.expire()
	}
	f.do(f.players[0], proto.Command{T: proto.CmdBuzz})
	f.do(f.players[0], proto.Command{T: proto.CmdAnswer, Text: answer})
	f.wantPhase(proto.PhaseReveal)
	f.expire()
}

// disputed доводит игру до голосования по апелляции: первый игрок берёт
// кнопку, отвечает мимо и оспаривает вердикт.
func (f *fixture) disputed() {
	f.t.Helper()
	f.openQuestion()
	f.do(f.players[0], proto.Command{T: proto.CmdBuzz})
	f.do(f.players[0], proto.Command{T: proto.CmdAnswer, Text: "мимо"})
	f.wantPhase(proto.PhaseBuzzOpen)
	f.expire()
	f.wantPhase(proto.PhaseDispute)
	f.do(f.players[0], proto.Command{T: proto.CmdDispute})
	f.wantPhase(proto.PhaseVoting)
}

// openQuestion доводит игру до открытой кнопки на вопросе 100 из темы A.
func (f *fixture) openQuestion() {
	f.t.Helper()
	f.start()
	f.do(f.screen, proto.Command{T: proto.CmdPick, ThemeIdx: 0, QuestionIdx: 0})
	f.wantPhase(proto.PhaseQuestionShown)
	f.expire()
	f.wantPhase(proto.PhaseBuzzOpen)
}

// --- лимит игроков ---

func TestPlayerLimit(t *testing.T) {
	f := newFixture(t, proto.MaxPlayers, false)

	_, err := f.g.join("", "Лишний", proto.RolePlayer, f.now)
	if err == nil {
		t.Fatal("одиннадцатый игрок вошёл, ожидался отказ")
	}
	if err.Code != proto.ErrRoomFull {
		t.Errorf("код ошибки = %s, ожидался %s", err.Code, proto.ErrRoomFull)
	}
}

// Реконнект не создаёт нового участника, поэтому лимит его не касается:
// иначе десятый игрок не смог бы вернуться в собственную игру.
func TestReconnectIgnoresPlayerLimit(t *testing.T) {
	f := newFixture(t, proto.MaxPlayers, false)
	last := f.players[len(f.players)-1]

	f.g.disconnect(last, f.now)

	back, err := f.g.join(last.token, last.name, proto.RolePlayer, f.now)
	if err != nil {
		t.Fatalf("реконнект десятого игрока: %s", err.Message)
	}
	if back != last {
		t.Fatal("реконнект создал нового участника вместо возврата на место")
	}
	if !back.connected {
		t.Error("вернувшийся игрок помечен отключённым")
	}
	if len(f.g.players) != proto.MaxPlayers {
		t.Errorf("игроков в комнате = %d, ожидалось %d", len(f.g.players), proto.MaxPlayers)
	}
}

func TestReconnectKeepsScoreAndName(t *testing.T) {
	f := newFixture(t, 2, false)
	f.players[0].score = 700

	f.g.disconnect(f.players[0], f.now)
	back, err := f.g.join(f.players[0].token, "Другое имя", proto.RolePlayer, f.now)
	if err != nil {
		t.Fatalf("реконнект: %s", err.Message)
	}
	if back.score != 700 {
		t.Errorf("баланс после реконнекта = %d, ожидалось 700", back.score)
	}
	if back.name != "Игрок 1" {
		t.Errorf("имя после реконнекта = %q, ожидалось %q", back.name, "Игрок 1")
	}
}

func TestJoinDuringGameRejected(t *testing.T) {
	f := newFixture(t, 2, false)
	f.start()

	if _, err := f.g.join("", "Опоздавший", proto.RolePlayer, f.now); err == nil {
		t.Fatal("новый игрок вошёл в идущую игру, ожидался отказ")
	}
}

// --- передача хода ---

func TestTurnPassesToRandomOnDisconnect(t *testing.T) {
	f := newFixture(t, 3, false)
	f.start()
	f.wantPhase(proto.PhasePick)

	gone := f.g.byID[f.g.turnID]
	f.g.disconnect(gone, f.now)

	if f.g.turnID == gone.id {
		t.Fatal("ход остался за отключившимся игроком")
	}
	next := f.g.byID[f.g.turnID]
	if next == nil || !next.connected {
		t.Fatalf("ход ушёл не подключённому игроку: %v", f.g.turnID)
	}
}

// Ход возвращается в игру через первого вернувшегося: иначе комната,
// из которой все вышли, застряла бы без ходящего.
func TestTurnGoesToFirstReturningPlayer(t *testing.T) {
	f := newFixture(t, 2, false)
	f.start()

	for _, p := range f.players {
		f.g.disconnect(p, f.now)
	}
	if f.g.turnID != "" {
		t.Fatalf("ход = %q, ожидалось, что он ничей", f.g.turnID)
	}

	back := f.players[1]
	if _, err := f.g.join(back.token, back.name, proto.RolePlayer, f.now); err != nil {
		t.Fatalf("реконнект: %s", err.Message)
	}
	if f.g.turnID != back.id {
		t.Errorf("ход = %q, ожидался %q", f.g.turnID, back.id)
	}
}

func TestReturnedPlayerDoesNotGetTurnBack(t *testing.T) {
	f := newFixture(t, 3, false)
	f.start()

	gone := f.g.byID[f.g.turnID]
	f.g.disconnect(gone, f.now)
	newTurn := f.g.turnID

	if _, err := f.g.join(gone.token, gone.name, proto.RolePlayer, f.now); err != nil {
		t.Fatalf("реконнект: %s", err.Message)
	}
	if f.g.turnID != newTurn {
		t.Errorf("ход после возврата = %q, ожидалось, что он останется у %q", f.g.turnID, newTurn)
	}
}

// --- выбор вопроса ---

func TestPlayerPickRequiresTurn(t *testing.T) {
	f := newFixture(t, 2, true)
	f.start()

	cmd := proto.Command{T: proto.CmdPick}
	f.refuse(f.host, cmd)
	if err := f.refuse(f.players[1], cmd); err.Code != proto.ErrNotYourTurn {
		t.Fatalf("код ошибки = %s, ожидался %s", err.Code, proto.ErrNotYourTurn)
	}
	f.do(f.players[0], cmd)
}

func TestPickTakenCellRejected(t *testing.T) {
	f := newFixture(t, 2, false)
	f.openQuestion()

	// Довести вопрос до конца и вернуться к сетке.
	f.expire()
	f.wantPhase(proto.PhaseReveal)
	f.expire()
	f.wantPhase(proto.PhasePick)

	f.g.turnID = f.players[0].id
	err := f.refuse(f.screen, proto.Command{T: proto.CmdPick, ThemeIdx: 0, QuestionIdx: 0})
	if err.Code != proto.ErrTaken {
		t.Errorf("код ошибки = %s, ожидался %s", err.Code, proto.ErrTaken)
	}
}

// --- кнопка и ответ ---

func TestSecondBuzzRejected(t *testing.T) {
	f := newFixture(t, 3, false)
	f.openQuestion()

	f.do(f.players[0], proto.Command{T: proto.CmdBuzz})
	f.wantPhase(proto.PhaseAnswering)

	err := f.refuse(f.players[1], proto.Command{T: proto.CmdBuzz})
	if err.Code != proto.ErrWrongPhase {
		t.Errorf("код ошибки = %s, ожидался %s", err.Code, proto.ErrWrongPhase)
	}
	if f.g.cur.answererID != f.players[0].id {
		t.Errorf("отвечает %q, ожидался %q", f.g.cur.answererID, f.players[0].id)
	}
}

func TestRevealWaitsForScreenPlayback(t *testing.T) {
	for _, kind := range []siq.AtomKind{siq.AtomAudio, siq.AtomVideo} {
		t.Run(string(kind), func(t *testing.T) {
			f := newFixture(t, 1, false)
			f.openQuestion()
			f.g.cur.q.Reveal = append(f.g.cur.q.Reveal, siq.Atom{Kind: kind, MediaID: "m2"})
			if kind == siq.AtomAudio {
				f.do(f.players[0], proto.Command{T: proto.CmdBuzz})
				f.do(f.players[0], proto.Command{T: proto.CmdAnswer, Text: "ответ a1"})
			} else {
				f.expire() // никто не нажал кнопку
			}
			f.wantPhase(proto.PhaseReveal)
			id := projected(t, f, proto.RoleScreen).Current.PlaybackID
			if id == 0 || projected(t, f, proto.RolePlayer).Current.PlaybackID != 0 {
				t.Fatal("идентификатор воспроизведения нужен только экрану")
			}
			done := proto.Command{T: proto.CmdMediaDone, PlaybackID: id}
			f.expire()
			f.advance(2 * time.Minute)
			f.wantPhase(proto.PhaseReveal)
			f.refuse(f.players[0], done)
			f.g.disconnect(f.screen, f.now)
			f.refuse(f.screen, done)
			f.mustJoin(f.screen.token, "", proto.RoleScreen)
			f.do(f.screen, done)
			f.wantPhase(proto.PhasePick)
			f.refuse(f.screen, done)
		})
	}
}

func TestShortAnswerMediaKeepsRevealTimer(t *testing.T) {
	f := newFixture(t, 1, false)
	f.openQuestion()
	f.g.cur.q.Reveal = []siq.Atom{{Kind: siq.AtomVideo, MediaID: "m2"}}
	f.expire()
	f.advance(time.Second)
	f.do(f.screen, proto.Command{T: proto.CmdMediaDone, PlaybackID: f.g.cur.playbackID})
	f.wantPhase(proto.PhaseReveal)
	if f.g.remainingMS(f.now) != revealMS-1000 {
		t.Fatal("короткий ролик изменил время показа ответа")
	}
	f.expire()
	f.wantPhase(proto.PhasePick)
}

func TestAnswerMediaOutlivesAppealWindow(t *testing.T) {
	for _, vote := range []bool{false, true} {
		f := newFixture(t, 2, true)
		f.openQuestion()
		f.g.cur.q.Reveal = []siq.Atom{{Kind: siq.AtomAudio, MediaID: "m2"}}
		f.do(f.players[0], proto.Command{T: proto.CmdBuzz})
		f.do(f.host, proto.Command{T: proto.CmdJudge})
		f.expire()
		f.wantPhase(proto.PhaseDispute)
		done := proto.Command{T: proto.CmdMediaDone, PlaybackID: f.g.cur.playbackID}
		if vote {
			f.do(f.players[0], proto.Command{T: proto.CmdDispute})
			f.do(f.screen, done)
			f.wantPhase(proto.PhaseVoting)
			f.do(f.players[1], proto.Command{T: proto.CmdVote, Accept: true})
			f.wantPhase(proto.PhaseReveal)
			f.expire()
		} else {
			f.expire()
			f.wantPhase(proto.PhaseReveal)
			f.refuse(f.players[0], proto.Command{T: proto.CmdDispute})
			f.do(f.screen, done)
		}
		f.wantPhase(proto.PhasePick)
	}
}

func TestNobodyBuzzedGoesToReveal(t *testing.T) {
	f := newFixture(t, 2, false)
	f.openQuestion()

	f.expire()
	f.wantPhase(proto.PhaseReveal)
	for _, p := range f.players {
		if p.score != 0 {
			t.Errorf("баланс %s = %d, за несыгранный вопрос штрафа быть не должно", p.name, p.score)
		}
	}
}

// Неверный ответ штрафует и оставляет вопрос открытым для остальных.
func TestWrongAnswerReopensBuzz(t *testing.T) {
	f := newFixture(t, 3, true)
	f.openQuestion()

	f.do(f.players[0], proto.Command{T: proto.CmdBuzz})
	f.wantPhase(proto.PhaseJudging)
	f.do(f.host, proto.Command{T: proto.CmdJudge, Accept: false})

	f.wantPhase(proto.PhaseBuzzOpen)
	if f.players[0].score != -100 {
		t.Errorf("баланс = %d, ожидался -100", f.players[0].score)
	}
	if !f.g.cur.wrong[f.players[0].id] {
		t.Error("ответивший неверно не помечен")
	}

	err := f.refuse(f.players[0], proto.Command{T: proto.CmdBuzz})
	if err.Code != proto.ErrForbidden {
		t.Errorf("код ошибки = %s, ожидался %s", err.Code, proto.ErrForbidden)
	}
}

func TestBalanceGoesNegative(t *testing.T) {
	f := newFixture(t, 1, true)
	f.openQuestion()

	f.do(f.players[0], proto.Command{T: proto.CmdBuzz})
	f.do(f.host, proto.Command{T: proto.CmdJudge, Accept: false})

	if f.players[0].score >= 0 {
		t.Errorf("баланс = %d, ожидалось отрицательное значение", f.players[0].score)
	}
}

func TestCorrectAnswerGivesTurn(t *testing.T) {
	f := newFixture(t, 2, true)
	f.openQuestion()

	f.do(f.players[1], proto.Command{T: proto.CmdBuzz})
	f.do(f.host, proto.Command{T: proto.CmdJudge, Accept: true})

	f.wantPhase(proto.PhaseReveal)
	if f.players[1].score != 100 {
		t.Errorf("баланс = %d, ожидался 100", f.players[1].score)
	}
	if f.g.turnID != f.players[1].id {
		t.Errorf("ход = %q, ожидался %q", f.g.turnID, f.players[1].id)
	}
}

// Не ответил вовремя — то же самое, что ответил неверно.
func TestAnswerTimeoutCountsAsWrong(t *testing.T) {
	f := newFixture(t, 2, false)
	f.openQuestion()

	f.do(f.players[0], proto.Command{T: proto.CmdBuzz})
	f.wantPhase(proto.PhaseAnswering)
	f.expire()

	if f.players[0].score != -100 {
		t.Errorf("баланс = %d, ожидался -100", f.players[0].score)
	}
}

// --- сверка ответа ---

// answerTo — правильный ответ на вопрос, открытый через openQuestion.
const answerTo = "ответ a1"

func TestExactAnswerAccepted(t *testing.T) {
	f := newFixture(t, 2, false)
	f.openQuestion()

	f.do(f.players[0], proto.Command{T: proto.CmdBuzz})
	f.do(f.players[0], proto.Command{T: proto.CmdAnswer, Text: answerTo})

	f.wantPhase(proto.PhaseReveal)
	if f.players[0].score != 100 {
		t.Errorf("баланс = %d, ожидался 100", f.players[0].score)
	}
	if f.g.cur.verdict != proto.VerdictCorrect {
		t.Errorf("вердикт = %q, ожидался %q", f.g.cur.verdict, proto.VerdictCorrect)
	}
}

// Регистр — единственное, что разрешено не совпадать.
func TestAnswerIgnoresCaseAndSpaces(t *testing.T) {
	for _, text := range []string{"ОТВЕТ A1", "  ответ a1  ", "Ответ A1"} {
		f := newFixture(t, 2, false)
		f.openQuestion()
		f.do(f.players[0], proto.Command{T: proto.CmdBuzz})
		f.do(f.players[0], proto.Command{T: proto.CmdAnswer, Text: text})

		if f.players[0].score != 100 {
			t.Errorf("ответ %q: баланс = %d, ожидался 100", text, f.players[0].score)
		}
	}
}

// Любое расхождение — неверно, даже близкое по смыслу.
func TestWrongAnswerPenalizedAndOffersDispute(t *testing.T) {
	f := newFixture(t, 3, false)
	f.openQuestion()

	f.do(f.players[0], proto.Command{T: proto.CmdBuzz})
	f.do(f.players[0], proto.Command{T: proto.CmdAnswer, Text: "ответ a"})

	f.wantPhase(proto.PhaseBuzzOpen)
	if f.players[0].score != -100 {
		t.Errorf("баланс = %d, ожидался -100", f.players[0].score)
	}
	if f.g.cur.rejected[f.players[0].id] != "ответ a" {
		t.Fatal("не сохранён отклонённый ответ")
	}
}

// --- апелляция ---

func TestDisputeOnlyByAnswerer(t *testing.T) {
	f := newFixture(t, 3, false)
	f.openQuestion()
	f.do(f.players[0], proto.Command{T: proto.CmdBuzz})
	f.do(f.players[0], proto.Command{T: proto.CmdAnswer, Text: "мимо"})

	f.expire()
	err := f.refuse(f.players[1], proto.Command{T: proto.CmdDispute})
	if err.Code != proto.ErrForbidden {
		t.Errorf("код ошибки = %s, ожидался %s", err.Code, proto.ErrForbidden)
	}
}

// Не стал спорить — вердикт остаётся, вопрос достаётся остальным.
func TestDisputeWindowExpires(t *testing.T) {
	f := newFixture(t, 3, false)
	f.openQuestion()
	f.do(f.players[0], proto.Command{T: proto.CmdBuzz})
	f.do(f.players[0], proto.Command{T: proto.CmdAnswer, Text: "мимо"})

	f.expire()
	f.wantPhase(proto.PhaseDispute)
	f.expire()
	f.wantPhase(proto.PhasePick)
	if f.players[0].score != -100 {
		t.Errorf("баланс = %d, ожидался -100", f.players[0].score)
	}
}

func TestDisputeAnswererDoesNotVote(t *testing.T) {
	f := newFixture(t, 3, false)
	f.disputed()

	err := f.refuse(f.players[0], proto.Command{T: proto.CmdVote, Accept: true})
	if err.Code != proto.ErrForbidden {
		t.Errorf("код ошибки = %s, ожидался %s", err.Code, proto.ErrForbidden)
	}
}

// Половины согласных достаточно: из двух судей хватает одного.
func TestDisputeAcceptedRecountsAnswer(t *testing.T) {
	f := newFixture(t, 3, false)
	f.disputed()

	f.do(f.players[1], proto.Command{T: proto.CmdVote, Accept: true})
	f.do(f.players[2], proto.Command{T: proto.CmdVote, Accept: false})

	if f.players[0].score != 100 {
		t.Errorf("баланс = %d, ожидался 100: апелляция принята, ответ засчитан", f.players[0].score)
	}
	if f.g.turnID != f.players[0].id {
		t.Errorf("ход = %q, ожидался %q", f.g.turnID, f.players[0].id)
	}
	f.wantPhase(proto.PhaseReveal)
}

// Согласных меньше половины — ответ остаётся ошибочным.
func TestDisputeRejectedKeepsWrong(t *testing.T) {
	f := newFixture(t, 4, false)
	f.disputed()

	f.do(f.players[1], proto.Command{T: proto.CmdVote, Accept: true})
	f.do(f.players[2], proto.Command{T: proto.CmdVote, Accept: false})
	f.do(f.players[3], proto.Command{T: proto.CmdVote, Accept: false})

	if f.players[0].score != -100 {
		t.Errorf("баланс = %d, ожидался -100: один согласный из трёх", f.players[0].score)
	}
	f.wantPhase(proto.PhaseReveal)
}

// Молчание — не поддержка: не проголосовавшие считаются несогласными.
func TestDisputeSilenceCountsAgainst(t *testing.T) {
	f := newFixture(t, 4, false)
	f.disputed()

	f.do(f.players[1], proto.Command{T: proto.CmdVote, Accept: true})
	f.expire()

	if f.players[0].score != -100 {
		t.Errorf("баланс = %d, ожидался -100: согласился один из трёх", f.players[0].score)
	}
}

// После апелляции вопрос закрыт: ради голосования правильный ответ показали
// всем, дожимать его больше нельзя.
func TestQuestionClosesAfterDispute(t *testing.T) {
	f := newFixture(t, 3, false)
	f.disputed()

	f.do(f.players[1], proto.Command{T: proto.CmdVote, Accept: false})
	f.do(f.players[2], proto.Command{T: proto.CmdVote, Accept: false})

	f.wantPhase(proto.PhaseReveal)
}

// Окно апелляции открывается даже в одиночной игре: иначе человек видит
// только списанные очки и не понимает, куда делась кнопка.
func TestDisputeOfferedEvenWithoutJudges(t *testing.T) {
	f := newFixture(t, 1, false)
	f.openQuestion()

	f.do(f.players[0], proto.Command{T: proto.CmdBuzz})
	f.do(f.players[0], proto.Command{T: proto.CmdAnswer, Text: "мимо"})

	f.wantPhase(proto.PhaseDispute)
}

// Но пройти она не может: судить некому, и это выясняется сразу, а не
// после таймаута.
func TestDisputeWithoutJudgesRejectedAtOnce(t *testing.T) {
	f := newFixture(t, 1, false)
	f.openQuestion()
	f.do(f.players[0], proto.Command{T: proto.CmdBuzz})
	f.do(f.players[0], proto.Command{T: proto.CmdAnswer, Text: "мимо"})

	f.do(f.players[0], proto.Command{T: proto.CmdDispute})

	f.wantPhase(proto.PhaseReveal)
	if f.players[0].score != -100 {
		t.Errorf("баланс = %d, ожидался -100: апелляцию некому поддержать", f.players[0].score)
	}
}

// --- пауза и закрытие ---

func TestScreenDisconnectPausesAndFreezesTimer(t *testing.T) {
	f := newFixture(t, 2, false)
	f.openQuestion()
	left := f.g.deadline.Sub(f.now)

	f.g.disconnect(f.screen, f.now)
	if !f.g.paused {
		t.Fatal("комната не встала на паузу")
	}

	// Время идёт, но фаза стоит.
	f.advance(left + time.Second)
	f.wantPhase(proto.PhaseBuzzOpen)

	if _, err := f.g.join(f.screen.token, "", proto.RoleScreen, f.now); err != nil {
		t.Fatalf("реконнект экрана: %s", err.Message)
	}
	if f.g.paused {
		t.Fatal("комната осталась на паузе после возврата экрана")
	}
	if got := f.g.deadline.Sub(f.now); got != left {
		t.Errorf("остаток фазы = %v, ожидался %v", got, left)
	}
}

func TestPausedRoomRejectsCommands(t *testing.T) {
	f := newFixture(t, 2, false)
	f.openQuestion()
	f.g.disconnect(f.screen, f.now)

	err := f.refuse(f.players[0], proto.Command{T: proto.CmdBuzz})
	if err.Code != proto.ErrWrongPhase {
		t.Errorf("код ошибки = %s, ожидался %s", err.Code, proto.ErrWrongPhase)
	}
}

func TestRoomClosesAfterScreenGrace(t *testing.T) {
	f := newFixture(t, 2, false)
	f.start()
	f.g.disconnect(f.screen, f.now)

	f.advance(screenGrace - time.Second)
	if f.g.closed {
		t.Fatal("комната закрылась раньше минуты")
	}

	f.advance(2 * time.Second)
	if !f.g.closed {
		t.Fatal("комната не закрылась через минуту без экрана")
	}
}

func TestPlayerDisconnectDoesNotPause(t *testing.T) {
	f := newFixture(t, 2, false)
	f.openQuestion()

	f.g.disconnect(f.players[1], f.now)
	if f.g.paused {
		t.Error("отвал игрока поставил комнату на паузу")
	}
}

// --- смена раундов и конец игры ---

// Вопросы раунда кончились — идёт заставка, а за ней следующий раунд
// со свежей сеткой.
func TestNextRoundStartsAfterLastQuestion(t *testing.T) {
	f := newFixtureWith(t, 2, false, testPack2())
	f.start()

	f.playQuestion(0, 0, "ответ r1a")
	f.wantPhase(proto.PhasePick)
	f.playQuestion(0, 1, "ответ r1b")

	f.wantPhase(proto.PhaseRoundOver)
	if f.g.roundIdx != 0 {
		t.Fatalf("на заставке номер раунда = %d, ожидался 0", f.g.roundIdx)
	}
	// Экран показывает, что будет дальше: Round всё ещё описывает доигранный.
	if got := f.g.snapshot(f.now).NextRoundName; got != "Раунд 2" {
		t.Errorf("следующий раунд = %q, ожидался %q", got, "Раунд 2")
	}

	f.expire()
	f.wantPhase(proto.PhasePick)
	if f.g.roundIdx != 1 {
		t.Fatalf("номер раунда = %d, ожидался 1", f.g.roundIdx)
	}
	if name := f.g.pack.Rounds[f.g.roundIdx].Name; name != "Раунд 2" {
		t.Errorf("играем раунд %q, ожидался %q", name, "Раунд 2")
	}
	for i, theme := range f.g.taken {
		for j, taken := range theme {
			if taken {
				t.Errorf("клетка %d/%d нового раунда помечена сыгранной", i, j)
			}
		}
	}
	if f.g.turnID == "" {
		t.Error("в новом раунде некому ходить")
	}
}

// Раунды кончились — игра завершается и объявляет победителя.
func TestGameOverAfterLastRound(t *testing.T) {
	f := newFixtureWith(t, 2, false, testPack2())
	f.start()

	f.playQuestion(0, 0, "ответ r1a")
	f.playQuestion(0, 1, "ответ r1b")
	f.wantPhase(proto.PhaseRoundOver)
	f.expire()

	f.playQuestion(0, 0, "ответ r2a")
	f.wantPhase(proto.PhasePick)
	f.playQuestion(0, 1, "ответ r2b")

	f.wantPhase(proto.PhaseGameOver)

	st := f.g.snapshot(f.now)
	if len(st.WinnerIDs) != 1 || st.WinnerIDs[0] != f.players[0].id {
		t.Fatalf("победители = %v, ожидался только %q", st.WinnerIDs, f.players[0].id)
	}
	// 100 + 200 + 300 + 400
	if f.players[0].score != 1000 {
		t.Errorf("баланс победителя = %d, ожидался 1000", f.players[0].score)
	}
	if f.g.deadline != (time.Time{}) {
		t.Error("после конца игры остался работающий таймер")
	}
}

func TestGameOverPicksWinners(t *testing.T) {
	f := newFixture(t, 2, false)
	f.start()

	f.players[0].score = 300
	f.players[1].score = 300
	for i := range f.g.taken {
		for j := range f.g.taken[i] {
			f.g.taken[i][j] = true
		}
	}
	f.g.advance(f.now)

	f.wantPhase(proto.PhaseGameOver)
	if got := len(f.g.winners()); got != 2 {
		t.Errorf("победителей = %d, при равных балансах ожидалось 2", got)
	}
}

// --- права ведущего ---

func TestSetBalanceScreenOnly(t *testing.T) {
	f := newFixture(t, 2, true)
	f.start()

	f.refuse(f.players[0], proto.Command{T: proto.CmdSetBalance, PlayerID: f.players[1].id, Value: 999})

	f.refuse(f.host, proto.Command{T: proto.CmdSetBalance, PlayerID: f.players[1].id, Value: 999})
	f.do(f.screen, proto.Command{T: proto.CmdSetBalance, PlayerID: f.players[1].id, Value: 999})
	if f.players[1].score != 999 {
		t.Errorf("баланс = %d, ожидался 999", f.players[1].score)
	}
}

func TestJudgeRejectedWithoutHost(t *testing.T) {
	f := newFixture(t, 2, false)
	f.openQuestion()
	f.do(f.players[0], proto.Command{T: proto.CmdBuzz})

	f.refuse(f.players[1], proto.Command{T: proto.CmdJudge, Accept: true})
}

func TestSemanticCheckScoring(t *testing.T) {
	for _, accepted := range []siq.Credit{siq.NoCredit, siq.HalfCredit, siq.FullCredit} {
		f := newFixture(t, 2, false)
		f.openQuestion()
		calls := 0
		f.g.beginCheck = func(siq.Question, string, bool) { calls++ }
		p := f.players[0]
		f.do(p, proto.Command{T: proto.CmdBuzz})
		cmd := proto.Command{T: proto.CmdAnswer, Text: "другая формулировка"}
		f.do(p, cmd)
		f.wantPhase(proto.PhaseChecking)
		f.refuse(p, cmd)
		if calls != 1 || p.score != 0 || !f.g.deadline.IsZero() {
			t.Fatal("unexpected scoring or timer during check")
		}
		f.g.finishCheck(accepted, f.now)
		if accepted != siq.NoCredit {
			f.wantPhase(proto.PhaseReveal)
			want := 100
			if accepted == siq.HalfCredit {
				want = 50
			}
			if p.score != want {
				t.Fatal(p.score)
			}
		} else {
			f.wantPhase(proto.PhaseBuzzOpen)
			f.expire()
			f.wantPhase(proto.PhaseDispute)
			if p.score != -100 {
				t.Fatal(p.score)
			}
			f.do(p, proto.Command{T: proto.CmdDispute})
			f.wantPhase(proto.PhaseVoting)
		}
	}
}

func TestFirstRejectedPlayerToDisputeAtReveal(t *testing.T) {
	for _, hosted := range []bool{false, true} {
		f := newFixture(t, 4, hosted)
		f.openQuestion()
		for i, answer := range []string{"первая попытка", "вторая попытка", "", "ответ a1"} {
			p := f.players[i]
			f.do(p, proto.Command{T: proto.CmdBuzz})
			if answer == "" {
				f.expire()
			} else if hosted {
				f.do(f.host, proto.Command{T: proto.CmdJudge, Accept: i == 3})
			} else {
				f.do(p, proto.Command{T: proto.CmdAnswer, Text: answer})
			}
			if i < 3 {
				f.refuse(f.players[0], proto.Command{T: proto.CmdDispute})
			}
		}
		f.wantPhase(proto.PhaseDispute)
		cur := projected(t, f, proto.RolePlayer).Current
		if len(cur.Answers) == 0 || len(cur.AppealEligible) != 2 {
			t.Fatalf("unexpected reveal: %+v", cur)
		}
		f.refuse(f.players[2], proto.Command{T: proto.CmdDispute})
		f.refuse(f.players[3], proto.Command{T: proto.CmdDispute})
		f.do(f.players[1], proto.Command{T: proto.CmdDispute})
		f.refuse(f.players[0], proto.Command{T: proto.CmdDispute})
		if f.g.cur.answererID != f.players[1].id || (!hosted && f.g.cur.answerText != "вторая попытка") {
			t.Fatal("на голосование вынесен чужой ответ")
		}
		for _, i := range []int{0, 2, 3} {
			f.do(f.players[i], proto.Command{T: proto.CmdVote, Accept: true})
		}
		f.wantPhase(proto.PhaseReveal)
		if f.players[1].score != 100 || f.players[0].score != -100 || f.players[3].score != 100 {
			t.Fatal("неверный пересчёт очков")
		}
	}
}
