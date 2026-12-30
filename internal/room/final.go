package room

import (
	"math/rand"
	"slices"
	"sort"
	"time"

	"github.com/argad/party-maker/internal/proto"
)

// Порядок фиксируем до ставок. Изменения счёта при раскрытии его не меняют.
type finalRound struct {
	players  []proto.FinalPlayer
	themes   []proto.FinalTheme
	removed  int
	selected int // индекс последней темы после вычёркивания
	index    int // чей ответ раскрываем
}

func (f *finalRound) current() *proto.FinalPlayer { return &f.players[f.index] }

func (g *game) startFinal(now time.Time) {
	f := &finalRound{}
	for _, p := range g.players {
		if p.score > 0 {
			f.players = append(f.players, proto.FinalPlayer{ID: p.id})
		}
	}
	g.turnID = ""
	if len(f.players) == 0 {
		g.finish()
		return
	}
	g.final = f
	sort.SliceStable(f.players, func(i, j int) bool {
		return g.byID[f.players[i].ID].score < g.byID[f.players[j].ID].score
	})
	for _, theme := range g.pack.Final.Themes {
		f.themes = append(f.themes, proto.FinalTheme{Name: theme.Name})
	}
	g.nextFinalTurn(now)
}

func (g *game) nextFinalTurn(now time.Time) {
	f := g.final
	if len(f.themes)-f.removed == 1 {
		f.selected = slices.IndexFunc(f.themes, func(t proto.FinalTheme) bool { return !t.Removed })
		g.turnID = ""
		g.phase = proto.PhaseFinalBet
		g.deadline = now.Add(30 * time.Second)
		return
	}
	g.turnID = f.players[f.removed%len(f.players)].ID
	g.phase = proto.PhaseFinalEliminate
	g.deadline = now.Add(15 * time.Second)
}

func (f *finalRound) randomTheme(rnd *rand.Rand) int {
	var remaining []int
	for i, t := range f.themes {
		if !t.Removed {
			remaining = append(remaining, i)
		}
	}
	return remaining[rnd.Intn(len(remaining))]
}

func (g *game) removeTheme(i int, now time.Time) {
	g.final.themes[i].Removed = true
	g.final.removed++
	g.nextFinalTurn(now)
}

func (g *game) cmdFinal(p *participant, c proto.Command, now time.Time) *proto.Error {
	f := g.final
	if f == nil || g.phase == proto.PhaseGameOver || !now.Before(g.deadline) {
		return errf(proto.ErrWrongPhase, "сейчас нет такого действия в финале")
	}
	i := slices.IndexFunc(f.players, func(entry proto.FinalPlayer) bool { return entry.ID == p.id })
	if i < 0 {
		return errf(proto.ErrForbidden, "участвуют только финалисты")
	}
	entry := &f.players[i]
	switch {
	case c.T == proto.CmdEliminate && g.phase == proto.PhaseFinalEliminate:
		if p.id != g.turnID {
			return errf(proto.ErrNotYourTurn, "сейчас не ваш ход")
		}
		if c.ThemeIdx < 0 || c.ThemeIdx >= len(f.themes) || f.themes[c.ThemeIdx].Removed {
			return errf(proto.ErrBadRequest, "эта тема недоступна")
		}
		g.removeTheme(c.ThemeIdx, now)
	case c.T == proto.CmdBet && g.phase == proto.PhaseFinalBet:
		if entry.BetPlaced {
			return errf(proto.ErrTaken, "ставка уже принята")
		}
		if c.Value < 1 || c.Value > p.score {
			return errf(proto.ErrBadRequest, "ставка от 1 до %d", p.score)
		}
		entry.Bet, entry.BetPlaced = c.Value, true
		for _, other := range f.players {
			if !other.BetPlaced {
				return nil
			}
		}
		g.openFinalQuestion(now)
	case c.T == proto.CmdAnswer && g.phase == proto.PhaseFinalAnswer:
		if entry.Answered {
			return errf(proto.ErrTaken, "ответ уже принят")
		}
		text, err := answerText(c.Text)
		if err != nil {
			return err
		}
		entry.Answer, entry.Answered = text, true
		for _, other := range f.players {
			if !other.Answered {
				return nil
			}
		}
		g.reviewFinal(now)
	default:
		return errf(proto.ErrWrongPhase, "сейчас нет такого действия в финале")
	}
	return nil
}

func (g *game) openFinalQuestion(now time.Time) {
	for i := range g.final.players {
		p := &g.final.players[i]
		if !p.BetPlaced {
			p.Bet, p.BetPlaced = 1, true
		}
	}
	g.cur = g.finalQuestion()
	g.phase = proto.PhaseFinalAnswer
	g.deadline = now.Add(30 * time.Second)
}

func (g *game) finalQuestion() *currentQuestion {
	t := g.pack.Final.Themes[g.final.selected]
	q := t.Questions[0]
	q.Price = 0
	return &currentQuestion{themeName: t.Name, q: q}
}

// На каждого финалиста отдельная проверка, апелляция и таймер показа.
func (g *game) reviewFinal(now time.Time) {
	if g.final.index == len(g.final.players) {
		g.finish()
		return
	}
	p := g.final.current()
	g.cur = g.finalQuestion()
	g.cur.answererID, g.cur.answerText = p.ID, p.Answer
	switch {
	case !p.Answered:
		g.scoreFinal(false, now)
	case g.settings.HasHost && g.host != nil && g.host.connected:
		g.phase = proto.PhaseFinalJudge
		g.deadline = now.Add(20 * time.Second)
	default:
		g.checkAnswer(now)
	}
}

func (g *game) scoreFinal(correct bool, now time.Time) {
	p := g.final.current()
	// С этого момента ставка публична и служит ценой вопроса при апелляции.
	g.cur.q.Price = p.Bet
	delta := p.Bet
	p.Verdict = proto.VerdictCorrect
	if !correct {
		delta = -delta
		p.Verdict = proto.VerdictWrong
		if p.Answered && g.phase != proto.PhaseFinalJudge && len(g.eligibleVoters()) > 0 {
			g.cur.rejected = map[string]string{p.ID: p.Answer}
		}
	}
	g.cur.verdict = p.Verdict
	g.award(g.byID[p.ID], delta)
	g.startReveal(now)
}
