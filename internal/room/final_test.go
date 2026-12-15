package room

import (
	"fmt"
	"testing"
	"time"

	"github.com/argad/party-maker/internal/proto"
	"github.com/argad/party-maker/internal/siq"
)

func finalFixture(t *testing.T, host bool, themes int, scores ...int) *fixture {
	t.Helper()
	pack := testPack()
	pack.Rounds[0].Themes = pack.Rounds[0].Themes[:1]
	pack.Rounds[0].Themes[0].Questions = pack.Rounds[0].Themes[0].Questions[:1]
	pack.Final = &siq.Round{Name: "Последний бой"}
	for i := range themes {
		q := siq.Question{
			Scenario: []siq.Atom{{Kind: siq.AtomText, Text: "Вопрос"}, {Kind: siq.AtomImage, MediaID: "m1"}},
			Answers:  []string{fmt.Sprintf("Ответ %d", i)},
			Reveal:   []siq.Atom{{Kind: siq.AtomImage, MediaID: "m1"}},
		}
		pack.Final.Themes = append(pack.Final.Themes, siq.Theme{Name: fmt.Sprintf("Тема %d", i), Questions: []siq.Question{q}})
	}
	f := newFixtureWith(t, len(scores), host, pack)
	f.start()
	for i, score := range scores {
		f.players[i].score = score
	}
	f.do(f.screen, proto.Command{T: proto.CmdPick})
	f.do(f.screen, proto.Command{T: proto.CmdSkip})
	f.wantPhase(proto.PhaseRoundOver)
	if got := f.g.snapshot(f.now).NextRoundName; got != pack.Final.Name {
		t.Fatalf("дальше %q", got)
	}
	f.expire()
	return f
}

func TestFinalPlaybackPerAnswer(t *testing.T) {
	f := finalFixture(t, false, 1, 100, 200)
	f.g.pack.Final.Themes[0].Questions[0].Reveal = []siq.Atom{{Kind: siq.AtomVideo, MediaID: "m2"}}
	f.expire() // ставки
	f.expire() // никто не ответил
	f.expire() // время показа первого ответа
	f.wantPhase(proto.PhaseReveal)
	first := proto.Command{T: proto.CmdMediaDone, PlaybackID: f.g.cur.playbackID}
	f.do(f.screen, first)
	f.expire()
	f.wantPhase(proto.PhaseReveal)
	f.refuse(f.screen, first)
	f.do(f.screen, proto.Command{T: proto.CmdMediaDone, PlaybackID: f.g.cur.playbackID})
	f.wantPhase(proto.PhaseGameOver)
}

func TestFinalOrderStakesAndPrivacy(t *testing.T) {
	f := finalFixture(t, false, 4, 500, 0, 200, -50)
	a, b, out := f.players[2], f.players[0], f.players[1]
	f.wantPhase(proto.PhaseFinalEliminate)
	st := f.g.snapshot(f.now)
	if st.TurnPlayerID != a.id || st.Current != nil || st.Round != nil || len(st.Final.Players) != 2 {
		t.Fatal("неверный состав или ход")
	}
	drop := proto.Command{T: proto.CmdEliminate}
	f.refuse(b, drop)
	f.refuse(f.screen, drop)
	f.refuse(a, proto.Command{T: proto.CmdEliminate, ThemeIdx: -1})
	f.do(a, drop)
	f.refuse(b, drop)
	f.do(b, proto.Command{T: proto.CmdEliminate, ThemeIdx: 2})
	f.do(a, proto.Command{T: proto.CmdEliminate, ThemeIdx: 1})
	f.wantPhase(proto.PhaseFinalBet)
	if st.Final.Themes[0].Removed || f.g.snapshot(f.now).Current != nil {
		t.Fatal("изменился старый снимок или вопрос открыт до ставок")
	}
	bet := proto.Command{T: proto.CmdBet, Value: 200}
	f.refuse(out, bet)
	f.refuse(a, proto.Command{T: proto.CmdBet, Value: 201})
	f.refuse(a, proto.Command{T: proto.CmdBet, Value: 0})
	f.refuse(f.screen, proto.Command{T: proto.CmdSetBalance, PlayerID: a.id, Value: 300})
	f.do(a, bet)
	f.refuse(a, bet)
	f.do(b, proto.Command{T: proto.CmdBet, Value: 100})
	f.wantPhase(proto.PhaseFinalAnswer)
	if f.g.cur.themeName != "Тема 3" || f.g.remainingMS(f.now) != 30000 {
		t.Fatal("неверная тема или время ответа")
	}
	f.refuse(f.screen, proto.Command{T: proto.CmdSkip})
	f.refuse(out, proto.Command{T: proto.CmdAnswer, Text: "нет"})
	f.refuse(a, proto.Command{T: proto.CmdAnswer, Text: "  "})
	ans := proto.Command{T: proto.CmdAnswer, Text: "нет"}
	f.do(b, ans)
	f.refuse(b, ans)
	f.g.disconnect(b, f.now)
	f.mustJoin(b.token, "", proto.RolePlayer)
	st = f.g.snapshot(f.now)
	for _, view := range []proto.State{st.Project(proto.RoleScreen), st.Project(proto.RoleHost), st.ProjectFor(proto.RolePlayer, a.id)} {
		secret := view.Final.Players[1]
		if !secret.Answered || !secret.BetPlaced || secret.Answer != "" || secret.Bet != 0 || view.Current.AnswerText != "" {
			t.Fatal("утечка ставки или ответа")
		}
	}
	own := st.ProjectFor(proto.RolePlayer, b.id)
	if own.Final.Players[1].Bet != 100 || own.Final.Players[1].Answer != "нет" || len(own.Current.Scenario) != 1 || own.Current.Answers != nil || own.Current.Reveal != nil {
		t.Fatal("неверная проекция игрока")
	}
	f.do(a, proto.Command{T: proto.CmdAnswer, Text: "Ответ 3"})
	f.wantPhase(proto.PhaseReveal)
	screen := f.g.snapshot(f.now).Project(proto.RoleScreen)
	if a.score != 400 || b.score != 500 || screen.Final.Players[1].Bet != 0 || screen.Final.Players[0].Bet != 200 || len(screen.Current.Reveal) != 1 {
		t.Fatal("раскрывать по одному")
	}
	f.expire()
	f.wantPhase(proto.PhaseDispute)
	if b.score != 400 {
		t.Fatal("не списана ставка")
	}
	f.expire()
	f.wantPhase(proto.PhaseGameOver)
	if len(f.g.winners()) != 2 {
		t.Fatal("должна быть ничья")
	}
}

func TestFinalHost(t *testing.T) {
	f := finalFixture(t, true, 1, 100, 200)
	f.wantPhase(proto.PhaseFinalBet)
	for _, p := range f.players {
		f.do(p, proto.Command{T: proto.CmdBet, Value: p.score})
	}
	for _, p := range f.players {
		f.do(p, proto.Command{T: proto.CmdAnswer, Text: p.name})
	}
	f.wantPhase(proto.PhaseFinalJudge)
	st := f.g.snapshot(f.now)
	a, b := f.players[0], f.players[1]
	host := st.Project(proto.RoleHost)
	if host.Current.AnswerText != a.name || host.Final.Players[0].Bet != 0 || host.Final.Players[1].Answer != "" || st.Project(proto.RoleScreen).Current.AnswerText != "" {
		t.Fatal("неверное раскрытие ведущему")
	}
	judge := proto.Command{T: proto.CmdJudge, Accept: true, PlayerID: a.id}
	f.refuse(b, judge)
	f.do(f.host, judge)
	f.wantPhase(proto.PhaseReveal)
	f.expire()
	f.refuse(f.host, judge)
	f.do(f.host, proto.Command{T: proto.CmdJudge, PlayerID: b.id})
	f.wantPhase(proto.PhaseReveal)
	f.expire()
	f.wantPhase(proto.PhaseGameOver)
	if a.score != 200 || b.score != 0 || f.g.winners()[0] != a.id {
		t.Fatal("ошибка судейства")
	}
}

func TestFinalTimeoutsAndPause(t *testing.T) {
	f := finalFixture(t, false, 2, 1, -1)
	f.expire()
	f.wantPhase(proto.PhaseFinalBet)
	f.advance(5 * time.Second)
	f.g.disconnect(f.screen, f.now)
	f.advance(42 * time.Second)
	f.mustJoin(f.screen.token, "", proto.RoleScreen)
	if f.g.remainingMS(f.now) != 25000 {
		t.Fatal("таймер ставки не замер")
	}
	f.expire()
	f.wantPhase(proto.PhaseFinalAnswer)
	f.expire()
	f.wantPhase(proto.PhaseReveal)
	if f.players[0].score != 0 || f.g.cur.q.Price != 1 {
		t.Fatal("молчание должно стоить минимальной ставки")
	}
	f.expire()
	f.wantPhase(proto.PhaseGameOver)
	if len(f.g.winners()) != 0 {
		t.Fatal("нет победителя с положительным счётом")
	}
}

func TestFinalNoPlayers(t *testing.T) {
	f := finalFixture(t, false, 1, 0, -10)
	f.wantPhase(proto.PhaseGameOver)
	if f.g.final != nil || len(f.g.winners()) != 0 {
		t.Fatal("финал без участников")
	}
}

func TestFinalJudgeTimeout(t *testing.T) {
	f := finalFixture(t, true, 1, 200, 200)
	f.expire()
	for _, p := range f.players {
		f.do(p, proto.Command{T: proto.CmdAnswer, Text: "Ответ 0"})
	}
	f.wantPhase(proto.PhaseFinalJudge)
	if f.g.cur.answererID != f.players[0].id {
		t.Fatal("при равенстве нужен порядок входа")
	}
	f.g.disconnect(f.host, f.now)
	f.expire()
	f.wantPhase(proto.PhaseReveal)
	f.expire()
	f.wantPhase(proto.PhaseReveal)
	f.expire()
	f.wantPhase(proto.PhaseGameOver)
	for _, p := range f.players {
		if p.score != 201 {
			t.Fatal("без ведущего нужна автоматическая проверка")
		}
	}
}

func TestFinalSemanticAndAppeal(t *testing.T) {
	f := finalFixture(t, false, 1, 100, 200)
	f.g.settings.MusicHalfCredit = true
	checked := 0
	f.g.beginCheck = func(_ siq.Question, text string, half bool) {
		checked++
		if half || text != "вариант" {
			t.Fatal("половина ставки недопустима")
		}
	}
	f.expire()
	a, b := f.players[0], f.players[1]
	f.do(a, proto.Command{T: proto.CmdAnswer, Text: "вариант"})
	f.do(b, proto.Command{T: proto.CmdAnswer, Text: "Ответ 0"})
	f.wantPhase(proto.PhaseChecking)
	if checked != 1 || f.g.snapshot(f.now).Project(proto.RoleScreen).Current.AnswerText != "" {
		t.Fatal("проверка должна быть закрытой")
	}
	f.g.finishCheck(siq.NoCredit, f.now)
	f.do(a, proto.Command{T: proto.CmdDispute})
	f.do(b, proto.Command{T: proto.CmdVote, Accept: true})
	if a.score != 101 || f.g.final.players[0].Verdict != proto.VerdictCorrect {
		t.Fatal("апелляция не засчитана")
	}
	f.expire()
	f.wantPhase(proto.PhaseReveal)
	if b.score != 201 || checked != 1 {
		t.Fatal("не проверен второй ответ")
	}
	f.expire()
	f.wantPhase(proto.PhaseGameOver)
}
