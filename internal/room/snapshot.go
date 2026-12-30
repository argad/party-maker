package room

import (
	"time"

	"github.com/argad/party-maker/internal/proto"
	"github.com/argad/party-maker/internal/siq"
)

// snapshot собирает полный снапшот комнаты. Перед отправкой он проходит через
// proto.State.Project — там из него вычищается всё, чего клиенту этой роли
// знать не положено.
//
// Содержимое ещё не открытых вопросов сюда не попадает by design: в сетке
// только цена и признак «сыграно».
func (g *game) snapshot(now time.Time) proto.State {
	st := proto.State{
		Room:         g.code,
		Phase:        g.phase,
		Paused:       g.paused,
		Settings:     g.settings,
		ScreenOnline: g.screen != nil && g.screen.connected,
		TurnPlayerID: g.turnID,
		RemainingMS:  g.remainingMS(now),
	}

	if g.narration != nil {
		n := *g.narration
		st.Narration = &n
	}
	if g.pack != nil {
		st.Pack = &proto.PackInfo{
			Name:      g.pack.Name,
			HasFinal:  g.pack.Final != nil,
			Rounds:    len(g.pack.Rounds),
			Questions: g.pack.QuestionCount(),
			Warnings:  g.pack.Warnings,
		}
	}

	st.Players = make([]proto.PlayerView, 0, len(g.players))
	for _, p := range g.players {
		st.Players = append(st.Players, view(p))
	}
	if g.host != nil {
		h := view(g.host)
		st.Host = &h
	}

	if g.final != nil {
		st.Final = &proto.FinalView{
			Name:    g.pack.Final.Name,
			Themes:  append([]proto.FinalTheme(nil), g.final.themes...),
			Players: append([]proto.FinalPlayer(nil), g.final.players...),
		}
	} else if g.pack != nil && g.phase != proto.PhaseSetup && g.phase != proto.PhaseLobby {
		st.Round = g.roundView()
	}
	if g.cur != nil {
		st.Current = g.currentView()
		if g.cur.speech.ID != "" {
			st.Current.Speech = g.speechURL(g.cur.speech)
			st.RemainingMS = 0 // технический предел, а не таймер чтения
		}
	}
	if g.phase == proto.PhaseRoundOver {
		if g.roundIdx+1 < len(g.pack.Rounds) {
			st.NextRoundName = g.pack.Rounds[g.roundIdx+1].Name
		} else if g.pack.Final != nil {
			st.NextRoundName = g.pack.Final.Name
		}
	}
	if g.phase == proto.PhaseGameOver {
		st.WinnerIDs = g.winners()
	}
	return st
}

// remainingMS — сколько осталось до конца фазы на момент отправки.
// Считается здесь, а не на клиенте, чтобы кривые часы телефона ни на что
// не влияли: клиент получает число миллисекунд и отсчитывает сам.
func (g *game) remainingMS(now time.Time) int {
	var left time.Duration
	switch {
	case g.paused:
		left = g.remaining
	case !g.deadline.IsZero():
		left = g.deadline.Sub(now)
	}
	if left <= 0 {
		return 0
	}
	return int(left / time.Millisecond)
}

func view(p *participant) proto.PlayerView {
	return proto.PlayerView{
		ID:        p.id,
		Name:      p.name,
		Score:     p.score,
		Connected: p.connected,
	}
}

func (g *game) roundView() *proto.RoundView {
	round := g.pack.Rounds[g.roundIdx]
	out := &proto.RoundView{
		Index:  g.roundIdx,
		Name:   round.Name,
		Themes: make([]proto.ThemeView, 0, len(round.Themes)),
	}
	for i, th := range round.Themes {
		tv := proto.ThemeView{
			Name:      th.Name,
			Questions: make([]proto.CellView, 0, len(th.Questions)),
		}
		for j, q := range th.Questions {
			tv.Questions = append(tv.Questions, proto.CellView{
				Price: q.Price,
				Taken: g.taken[i][j],
			})
		}
		out.Themes = append(out.Themes, tv)
	}
	return out
}

func (g *game) currentView() *proto.CurrentView {
	cur := &proto.CurrentView{
		ThemeName:     g.cur.themeName,
		Price:         g.cur.q.Price,
		Special:       string(g.cur.q.Special),
		Scenario:      g.atoms(g.cur.q.Scenario),
		Reveal:        g.atoms(g.cur.q.Reveal),
		PlaybackID:    g.cur.playbackID,
		Answers:       g.cur.q.Answers,
		AnswererID:    g.cur.answererID,
		AnswerText:    g.cur.answerText,
		Verdict:       g.cur.verdict,
		AIUnavailable: g.cur.aiUnavailable,
		Disputed:      g.cur.disputed,
	}

	for _, p := range g.players {
		if _, ok := g.cur.rejected[p.id]; ok && g.phase == proto.PhaseDispute {
			cur.AppealEligible = append(cur.AppealEligible, p.id)
		}
		if g.cur.passed[p.id] {
			cur.Passed = append(cur.Passed, p.id)
		}
		if g.cur.wrong[p.id] {
			cur.Wrong = append(cur.Wrong, p.id)
		}
	}

	if g.phase == proto.PhaseVoting {
		voters := g.eligibleVoters()
		// Апелляция проходит, если согласны не меньше половины: молчание
		// считается несогласием, поэтому порог берётся от всех, кто мог
		// голосовать, а не от подавших голос.
		vv := &proto.VoteView{Needed: (len(voters) + 1) / 2}
		for _, agree := range g.cur.votes {
			if agree {
				vv.For++
			} else {
				vv.Against++
			}
		}
		for _, p := range voters {
			if _, voted := g.cur.votes[p.id]; !voted {
				vv.Pending = append(vv.Pending, p.id)
			}
		}
		cur.Vote = vv
	}
	return cur
}

func (g *game) atoms(in []siq.Atom) []proto.AtomView {
	if len(in) == 0 {
		return nil
	}
	out := make([]proto.AtomView, 0, len(in))
	for _, a := range in {
		av := proto.AtomView{Kind: string(a.Kind)}
		if a.Kind == siq.AtomText {
			av.Text = a.Text
		} else {
			av.Src = "/media/" + g.code + "/" + a.MediaID
		}
		out = append(out, av)
	}
	return out
}
