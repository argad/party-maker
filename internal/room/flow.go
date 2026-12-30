package room

import (
	"strings"
	"time"

	"github.com/argad/party-maker/internal/proto"
	"github.com/argad/party-maker/internal/siq"
	"github.com/argad/party-maker/internal/tts"
)

// command разбирает команду клиента. Возвращает ошибку, которую надо отправить
// автору команды; nil означает, что команда принята.
//
// Проверки роли и фазы делаются здесь и только здесь: клиент может прислать
// что угодно в любой момент.
func (g *game) command(p *participant, c proto.Command, now time.Time) *proto.Error {
	if g.closed {
		return errf(proto.ErrRoomClosed, "комната закрыта")
	}
	// На паузе комната не принимает игровых команд: экран не видит, что
	// происходит, а часть игроков ещё не вернулась.
	if g.paused {
		return errf(proto.ErrWrongPhase, "комната на паузе, ждём возврата экрана")
	}

	switch c.T {
	case proto.CmdEliminate, proto.CmdBet:
		return g.cmdFinal(p, c, now)
	case proto.CmdSettings:
		return g.cmdSettings(p, c)
	case proto.CmdNarration:
		return g.cmdNarration(p, c)
	case proto.CmdStart:
		return g.cmdStart(p, now)
	case proto.CmdPick:
		return g.cmdPick(p, c, now)
	case proto.CmdMediaDone:
		if p.role != proto.RoleScreen {
			return errf(proto.ErrForbidden, "окончание воспроизведения подтверждает только экран")
		}
		if g.cur == nil || c.PlaybackID == 0 || c.PlaybackID != g.cur.playbackID {
			return errf(proto.ErrWrongPhase, "нет такого воспроизведения")
		}
		g.cur.playbackID = 0
		if g.phase == proto.PhaseQuestionShown {
			if g.cur.speech.ID != "" {
				g.cur.speech = tts.Clip{}
				if c.Failed && g.settings.ReadMS > 0 {
					g.deadline = now.Add(time.Duration(g.settings.ReadMS) * time.Millisecond)
					return nil
				}
			}
			g.openBuzz(now)
		} else if g.phase == proto.PhaseReveal && g.deadline.IsZero() {
			g.advance(now)
		}
		return nil
	case proto.CmdSkip:
		if p.role != proto.RoleScreen {
			return errf(proto.ErrForbidden, "вопрос пропускает только экран")
		}
		if g.cur == nil || g.final != nil {
			return errf(proto.ErrWrongPhase, "нет текущего вопроса")
		}
		g.advance(now)
		return nil
	case proto.CmdBuzz, proto.CmdPass:
		return g.cmdBuzzOrPass(p, c.T, now)
	case proto.CmdAnswer:
		if g.phase == proto.PhaseFinalAnswer {
			return g.cmdFinal(p, c, now)
		}
		return g.cmdAnswer(p, c, now)
	case proto.CmdDispute:
		return g.cmdDispute(p, now)
	case proto.CmdVote:
		return g.cmdVote(p, c, now)
	case proto.CmdJudge:
		return g.cmdJudge(p, c, now)
	case proto.CmdSetBalance:
		return g.cmdSetBalance(p, c)
	case proto.CmdSetTurn:
		return g.cmdSetTurn(p, c)
	default:
		return errf(proto.ErrBadRequest, "неизвестная команда %q", c.T)
	}
}

func (g *game) cmdSettings(p *participant, c proto.Command) *proto.Error {
	if p.role != proto.RoleScreen {
		return errf(proto.ErrForbidden, "настройки меняет только экран")
	}
	if g.phase != proto.PhaseSetup && g.phase != proto.PhaseLobby {
		return errf(proto.ErrWrongPhase, "настройки фиксируются на старте игры")
	}
	if c.Settings == nil {
		return errf(proto.ErrBadRequest, "настройки не переданы")
	}
	next := c.Settings.Normalize()
	if !next.HasHost && g.host != nil {
		return errf(proto.ErrBadRequest, "ведущий уже в комнате, отключить его нельзя")
	}
	g.settings = next
	return nil
}

func (g *game) cmdStart(p *participant, now time.Time) *proto.Error {
	if p.role != proto.RoleScreen {
		return errf(proto.ErrForbidden, "игру запускает экран")
	}
	if g.phase != proto.PhaseLobby {
		return errf(proto.ErrWrongPhase, "игра уже запущена")
	}
	if len(g.players) == 0 {
		return errf(proto.ErrBadRequest, "нет ни одного игрока")
	}
	if g.settings.HasHost && (g.host == nil || !g.host.connected) {
		return errf(proto.ErrBadRequest, "игра с ведущим, а ведущий не подключён")
	}

	g.phase = proto.PhasePick
	g.deadline = time.Time{}
	// Жребий бросается здесь; если первый ход назначает ведущий, комната ждёт
	// его команды setTurn с пустым ходом.
	if g.settings.FirstTurn == proto.FirstTurnRandom {
		g.assignTurn()
	}
	return nil
}

func (g *game) cmdPick(p *participant, c proto.Command, now time.Time) *proto.Error {
	if p.role != proto.RoleScreen && p.role != proto.RolePlayer {
		return errf(proto.ErrForbidden, "вопрос открывает игрок или экран")
	}
	if g.phase != proto.PhasePick {
		return errf(proto.ErrWrongPhase, "сейчас не выбор вопроса")
	}
	if p.role == proto.RolePlayer && p.id != g.turnID {
		return errf(proto.ErrNotYourTurn, "сейчас не ваш ход")
	}

	round := g.pack.Rounds[g.roundIdx]
	if c.ThemeIdx < 0 || c.ThemeIdx >= len(round.Themes) {
		return errf(proto.ErrBadRequest, "нет темы с номером %d", c.ThemeIdx)
	}
	theme := round.Themes[c.ThemeIdx]
	if c.QuestionIdx < 0 || c.QuestionIdx >= len(theme.Questions) {
		return errf(proto.ErrBadRequest, "нет вопроса с номером %d", c.QuestionIdx)
	}
	if g.taken[c.ThemeIdx][c.QuestionIdx] {
		return errf(proto.ErrTaken, "этот вопрос уже сыгран")
	}

	g.taken[c.ThemeIdx][c.QuestionIdx] = true
	g.cur = &currentQuestion{
		themeIdx:    c.ThemeIdx,
		questionIdx: c.QuestionIdx,
		themeName:   theme.Name,
		q:           theme.Questions[c.QuestionIdx],
		rejected:    make(map[string]string),
		passed:      make(map[string]bool),
		wrong:       make(map[string]bool),
	}

	// Готовность фиксируем при выборе: не прерываем чтение, если
	// синтез закончился уже после показа вопроса.
	if g.narration != nil && g.narration.Voice != "" {
		if clip, ok := g.clips[tts.Text(g.cur.q)]; ok {
			g.cur.speech = clip
			g.phase = proto.PhaseQuestionShown
			g.waitForPlayback()
			// Страховка на случай, если браузер не пришлёт ни ended, ни error.
			g.deadline = now.Add(clip.Duration*100/time.Duration(g.narration.Speed) + 10*time.Second)
			return nil
		}
	}
	readMS := g.settings.ReadMS
	for _, atom := range g.cur.q.Scenario {
		if atom.Kind != siq.AtomAudio {
			continue
		}
		if g.settings.MusicReadMS == nil {
			g.phase = proto.PhaseQuestionShown
			g.waitForPlayback()
			return nil
		}
		readMS = *g.settings.MusicReadMS
		break
	}
	if readMS > 0 {
		g.phase = proto.PhaseQuestionShown
		g.deadline = now.Add(time.Duration(readMS) * time.Millisecond)
	} else {
		g.openBuzz(now)
	}
	return nil
}

func (g *game) cmdBuzzOrPass(p *participant, command string, now time.Time) *proto.Error {
	if p.role != proto.RolePlayer {
		return errf(proto.ErrForbidden, "кнопку жмут игроки")
	}
	if g.phase != proto.PhaseBuzzOpen {
		return errf(proto.ErrWrongPhase, "кнопка сейчас закрыта")
	}
	if g.cur.wrong[p.id] {
		return errf(proto.ErrForbidden, "вы уже отвечали на этот вопрос")
	}

	if g.cur.passed[p.id] {
		return errf(proto.ErrForbidden, "вы уже сказали пас")
	}
	if command == proto.CmdPass {
		g.cur.passed[p.id] = true
		if len(g.eligibleBuzzers()) == 0 {
			g.startReveal(now)
		}
		return nil
	}

	// Первым принимается тот, чья команда первой прочитана из канала комнаты.
	// Калибровки в MVP нет — см. docs/tech.md.
	g.cur.answererID = p.id
	g.cur.answerText = ""
	g.cur.aiUnavailable = false
	g.emit(proto.Event{Kind: proto.EventBuzzWon, PlayerID: p.id})

	limit := time.Duration(g.settings.AnswerMS) * time.Millisecond
	if g.settings.HasHost {
		// С ведущим игрок отвечает вслух, вводить ничего не нужно.
		g.phase = proto.PhaseJudging
	} else {
		g.phase = proto.PhaseAnswering
	}
	g.deadline = now.Add(limit)
	return nil
}

func (g *game) cmdAnswer(p *participant, c proto.Command, now time.Time) *proto.Error {
	if g.phase != proto.PhaseAnswering {
		return errf(proto.ErrWrongPhase, "сейчас не приём ответа")
	}
	if g.cur.answererID != p.id {
		return errf(proto.ErrForbidden, "отвечает тот, кто выиграл кнопку")
	}
	text, err := answerText(c.Text)
	if err != nil {
		return err
	}
	g.cur.answerText = text
	g.checkAnswer(now)
	return nil
}

func answerText(raw string) (string, *proto.Error) {
	text := strings.TrimSpace(raw)
	if text == "" {
		return "", errf(proto.ErrBadRequest, "пустой ответ")
	}
	if len([]rune(text)) > 200 {
		return "", errf(proto.ErrBadRequest, "ответ длиннее 200 символов")
	}
	return text, nil
}

// checkAnswer сверяет введённый ответ с паком.
//
// Совпал — засчитан сразу. Не совпал — сразу штраф, но у отвечающего есть
// окно, чтобы оспорить вердикт: формулировки в паках бывают такими, что
// буквальное совпадение недостижимо.
func (g *game) checkAnswer(now time.Time) {
	allowHalf := g.final == nil && g.settings.MusicHalfCredit
	matched := g.cur.q.ExactCredit(g.cur.answerText, allowHalf)
	if g.final != nil && matched == siq.NoCredit && g.cur.q.MatchesBeforeExplanation(g.cur.answerText) {
		matched = siq.FullCredit
	}
	if matched == siq.NoCredit && g.beginCheck != nil {
		g.phase = proto.PhaseChecking
		g.deadline = time.Time{}
		g.beginCheck(g.cur.q, g.cur.answerText, allowHalf)
		return
	}
	g.finishCheck(matched, now)
}

func (g *game) finishCheck(accepted siq.Credit, now time.Time) {
	if g.final != nil {
		g.scoreFinal(accepted == siq.FullCredit, now)
		return
	}
	if accepted == siq.NoCredit {
		g.cur.rejected[g.cur.answererID] = g.cur.answerText
	}
	g.resolveAnswer(accepted, now)
}

func (g *game) cmdDispute(p *participant, now time.Time) *proto.Error {
	if g.phase != proto.PhaseDispute {
		return errf(proto.ErrWrongPhase, "сейчас нечего оспаривать")
	}
	answer, eligible := g.cur.rejected[p.id]
	if p.role != proto.RolePlayer || !eligible {
		return errf(proto.ErrForbidden, "оспорить можно только свой отклонённый ответ")
	}

	g.cur.answererID = p.id
	g.cur.answerText = answer
	g.cur.verdict = proto.VerdictWrong
	g.cur.disputed = true
	g.cur.votes = make(map[string]bool)

	// Судить некому — апелляция отклоняется сразу, а не висит до таймаута.
	if len(g.eligibleVoters()) == 0 {
		g.tallyDispute(now)
		return nil
	}
	g.phase = proto.PhaseVoting
	g.deadline = now.Add(time.Duration(g.settings.VoteMS) * time.Millisecond)
	return nil
}

func (g *game) cmdVote(p *participant, c proto.Command, now time.Time) *proto.Error {
	if g.phase != proto.PhaseVoting {
		return errf(proto.ErrWrongPhase, "сейчас не голосование")
	}
	if p.role != proto.RolePlayer {
		return errf(proto.ErrForbidden, "голосуют игроки")
	}
	if p.id == g.cur.answererID {
		return errf(proto.ErrForbidden, "свою апелляцию не судят")
	}
	if _, voted := g.cur.votes[p.id]; voted {
		return errf(proto.ErrTaken, "вы уже проголосовали")
	}

	g.cur.votes[p.id] = c.Accept
	// Все успели — незачем ждать таймаут.
	if len(g.cur.votes) >= len(g.eligibleVoters()) {
		g.tallyDispute(now)
	}
	return nil
}

func (g *game) cmdJudge(p *participant, c proto.Command, now time.Time) *proto.Error {
	if p.role != proto.RoleHost {
		return errf(proto.ErrForbidden, "судит ведущий")
	}
	if g.phase == proto.PhaseFinalJudge {
		if p != g.host || c.PlayerID != g.cur.answererID {
			return errf(proto.ErrForbidden, "проверьте, чей ответ сейчас на экране")
		}
		g.scoreFinal(c.Accept, now)
		return nil
	}
	if g.phase != proto.PhaseJudging {
		return errf(proto.ErrWrongPhase, "сейчас нечего судить")
	}
	credit := siq.NoCredit
	if c.Accept {
		credit = siq.FullCredit
	}
	g.finishCheck(credit, now)
	return nil
}

func (g *game) cmdSetBalance(p *participant, c proto.Command) *proto.Error {
	if g.final != nil && g.phase != proto.PhaseGameOver {
		return errf(proto.ErrWrongPhase, "во время финала баланс зафиксирован")
	}
	if p.role != proto.RoleScreen {
		return errf(proto.ErrForbidden, "баланс правит экран")
	}
	target, ok := g.byID[c.PlayerID]
	if !ok || target.role != proto.RolePlayer {
		return errf(proto.ErrBadRequest, "нет игрока %q", c.PlayerID)
	}

	delta := c.Value - target.score
	target.score = c.Value
	g.emit(proto.Event{
		Kind:     proto.EventScoreChanged,
		PlayerID: target.id,
		Delta:    delta,
		Score:    target.score,
	})
	return nil
}

func (g *game) cmdSetTurn(p *participant, c proto.Command) *proto.Error {
	if p.role != proto.RoleHost {
		return errf(proto.ErrForbidden, "ход назначает ведущий")
	}
	if g.phase != proto.PhasePick && g.phase != proto.PhaseLobby {
		return errf(proto.ErrWrongPhase, "ход можно передать только перед выбором вопроса")
	}
	target, ok := g.byID[c.PlayerID]
	if !ok || target.role != proto.RolePlayer {
		return errf(proto.ErrBadRequest, "нет игрока %q", c.PlayerID)
	}
	if !target.connected {
		return errf(proto.ErrBadRequest, "игрок %q не в сети", target.name)
	}
	g.turnID = target.id
	return nil
}

// openBuzz открывает кнопку. Вызывается и в начале вопроса, и после неверного
// ответа: остальные могут дожать вопрос.
func (g *game) openBuzz(now time.Time) {
	if len(g.eligibleBuzzers()) == 0 {
		// Отвечать больше некому.
		g.startReveal(now)
		return
	}
	g.phase = proto.PhaseBuzzOpen
	g.cur.answererID = ""
	g.cur.answerText = ""
	g.cur.verdict = proto.VerdictNone
	g.deadline = now.Add(time.Duration(g.settings.BuzzMS) * time.Millisecond)
}

// resolveAnswer закрывает попытку ответа окончательно, без права спора:
// так судит ведущий и так же трактуется молчание в отведённое время.
//
// Верно — стоимость вопроса в плюс и ход к ответившему. Неверно — стоимость
// в минус, баланс может уйти в отрицательные значения, а вопрос остаётся
// открытым для остальных.
func (g *game) resolveAnswer(credit siq.Credit, now time.Time) {
	answerer := g.byID[g.cur.answererID]
	if answerer == nil {
		g.startReveal(now)
		return
	}

	if credit != siq.NoCredit {
		g.cur.verdict = proto.VerdictCorrect
		points := g.cur.q.Price
		if credit == siq.HalfCredit {
			points /= 2
			g.cur.verdict = proto.VerdictHalf
		}
		g.award(answerer, points)
		g.turnID = answerer.id
		g.startReveal(now)
		return
	}

	g.cur.verdict = proto.VerdictWrong
	g.penalize(answerer)
	g.afterWrong(now)
}

// penalize снимает стоимость вопроса и закрывает автору повторную попытку.
func (g *game) penalize(p *participant) {
	if p == nil {
		return
	}
	g.award(p, -g.cur.q.Price)
	g.cur.wrong[p.id] = true
}

func (g *game) award(p *participant, delta int) {
	p.score += delta
	g.emit(proto.Event{
		Kind:     proto.EventScoreChanged,
		PlayerID: p.id,
		Delta:    delta,
		Score:    p.score,
	})
}

// afterWrong возвращает вопрос остальным: они могут дожать его до таймаута.
func (g *game) afterWrong(now time.Time) {
	g.cur.votes = nil
	g.openBuzz(now)
}

// tallyDispute подводит итог апелляции.
//
// Согласных должно быть не меньше половины от всех, кто мог голосовать.
// Не проголосовавшие считаются несогласными: молчание — не поддержка.
func (g *game) tallyDispute(now time.Time) {
	voters := len(g.eligibleVoters())
	var yes, no int
	for _, agree := range g.cur.votes {
		if agree {
			yes++
		} else {
			no++
		}
	}

	accept := 2*yes >= voters && voters > 0
	g.emit(proto.Event{
		Kind:    proto.EventVoteResult,
		Accept:  accept,
		For:     yes,
		Against: no,
	})

	if accept {
		if answerer := g.byID[g.cur.answererID]; answerer != nil {
			// Возвращаем штраф и начисляем стоимость: итог такой же,
			// как если бы ответ сразу совпал.
			g.award(answerer, 2*g.cur.q.Price)
			delete(g.cur.wrong, answerer.id)
			g.cur.verdict = proto.VerdictCorrect
			if g.final != nil {
				g.final.current().Verdict = proto.VerdictCorrect
			} else {
				g.turnID = answerer.id
			}
		}
	}

	// В любом случае вопрос закрыт: ради голосования правильный ответ
	// показали всем, дожимать его больше нельзя.
	g.startReveal(now)
}

// У вопроса и ответа разные номера, даже если в паке совпадают файлы.
func (g *game) waitForPlayback() {
	g.nextPlaybackID++
	g.cur.playbackID = g.nextPlaybackID
}

func (g *game) startReveal(now time.Time) {
	// После голосования продолжается тот же показ, даже если запись уже закончилась.
	if !g.cur.disputed {
		for _, atom := range g.cur.q.Reveal {
			if atom.Kind == siq.AtomAudio || atom.Kind == siq.AtomVideo {
				g.waitForPlayback()
				break
			}
		}
	}
	if len(g.cur.rejected) > 0 && !g.cur.disputed {
		g.phase = proto.PhaseDispute
		g.deadline = now.Add(time.Duration(g.settings.AppealMS) * time.Millisecond)
		return
	}
	g.phase = proto.PhaseReveal
	g.deadline = now.Add(revealMS * time.Millisecond)
}

// advance возвращает игру к сетке после показа ответа.
func (g *game) advance(now time.Time) {
	g.cur = nil
	if g.final != nil {
		g.final.index++
		g.reviewFinal(now)
		return
	}

	if !g.roundDone() {
		g.phase = proto.PhasePick
		g.deadline = time.Time{}
		g.assignTurn()
		return
	}
	if g.roundIdx+1 >= len(g.pack.Rounds) && g.pack.Final == nil {
		g.finish()
		return
	}
	g.phase = proto.PhaseRoundOver
	g.deadline = now.Add(roundOverMS * time.Millisecond)
}

func (g *game) startRound(now time.Time) {
	if g.roundIdx+1 == len(g.pack.Rounds) {
		g.startFinal(now)
		return
	}
	g.roundIdx++
	g.resetGrid()
	g.phase = proto.PhasePick
	g.deadline = time.Time{}
	g.assignTurn()
}

func (g *game) finish() {
	g.phase = proto.PhaseGameOver
	g.deadline = time.Time{}
	g.turnID = ""
	g.emit(proto.Event{Kind: proto.EventGameOver, WinnerIDs: g.winners()})
}

func (g *game) winners() []string {
	if len(g.players) == 0 {
		return nil
	}
	best := g.players[0].score
	for _, p := range g.players[1:] {
		if p.score > best {
			best = p.score
		}
	}
	if g.pack != nil && g.pack.Final != nil && best <= 0 {
		return nil
	}
	var ids []string
	for _, p := range g.players {
		if p.score == best {
			ids = append(ids, p.id)
		}
	}
	return ids
}

func (g *game) roundDone() bool {
	for _, theme := range g.taken {
		for _, taken := range theme {
			if !taken {
				return false
			}
		}
	}
	return true
}

// assignTurn выдаёт ход, если его держать некому: в начале игры, после
// раунда или когда ходящий отвалился.
func (g *game) assignTurn() {
	if p, ok := g.byID[g.turnID]; ok && p.connected {
		return
	}
	online := g.connectedPlayers()
	if len(online) == 0 {
		// Ждём, пока хоть кто-то вернётся: ход получит первый вернувшийся.
		g.turnID = ""
		return
	}
	g.turnID = online[g.rnd.Intn(len(online))].id
}

func (g *game) connectedPlayers() []*participant {
	out := make([]*participant, 0, len(g.players))
	for _, p := range g.players {
		if p.connected {
			out = append(out, p)
		}
	}
	return out
}

// eligibleBuzzers — кто ещё может нажать кнопку на текущем вопросе.
func (g *game) eligibleBuzzers() []*participant {
	var out []*participant
	for _, p := range g.connectedPlayers() {
		if !g.cur.wrong[p.id] && !g.cur.passed[p.id] {
			out = append(out, p)
		}
	}
	return out
}

// eligibleVoters — все подключённые игроки, кроме отвечающего.
func (g *game) eligibleVoters() []*participant {
	var out []*participant
	for _, p := range g.connectedPlayers() {
		if p.id != g.cur.answererID {
			out = append(out, p)
		}
	}
	return out
}
