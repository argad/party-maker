package room

import (
	"strings"
	"time"

	"github.com/argad/party-maker/internal/proto"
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
	case proto.CmdSettings:
		return g.cmdSettings(p, c)
	case proto.CmdStart:
		return g.cmdStart(p, now)
	case proto.CmdPick:
		return g.cmdPick(p, c, now)
	case proto.CmdBuzz:
		return g.cmdBuzz(p, now)
	case proto.CmdAnswer:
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
	if p.role != proto.RolePlayer {
		return errf(proto.ErrForbidden, "вопрос выбирает игрок")
	}
	if g.phase != proto.PhasePick {
		return errf(proto.ErrWrongPhase, "сейчас не выбор вопроса")
	}
	if g.turnID != p.id {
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
		wrong:       make(map[string]bool),
	}

	if g.settings.ReadMS > 0 {
		g.phase = proto.PhaseQuestionShown
		g.deadline = now.Add(time.Duration(g.settings.ReadMS) * time.Millisecond)
	} else {
		g.openBuzz(now)
	}
	return nil
}

func (g *game) cmdBuzz(p *participant, now time.Time) *proto.Error {
	if p.role != proto.RolePlayer {
		return errf(proto.ErrForbidden, "кнопку жмут игроки")
	}
	if g.phase != proto.PhaseBuzzOpen {
		return errf(proto.ErrWrongPhase, "кнопка сейчас закрыта")
	}
	if g.cur.wrong[p.id] {
		return errf(proto.ErrForbidden, "вы уже отвечали на этот вопрос")
	}

	// Первым принимается тот, чья команда первой прочитана из канала комнаты.
	// Калибровки в MVP нет — см. docs/tech.md.
	g.cur.answererID = p.id
	g.cur.answerText = ""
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
	text := strings.TrimSpace(c.Text)
	if text == "" {
		return errf(proto.ErrBadRequest, "пустой ответ")
	}
	if len([]rune(text)) > 200 {
		return errf(proto.ErrBadRequest, "ответ длиннее 200 символов")
	}

	g.cur.answerText = text
	g.checkAnswer(now)
	return nil
}

// checkAnswer сверяет введённый ответ с паком.
//
// Совпал — засчитан сразу. Не совпал — сразу штраф, но у отвечающего есть
// окно, чтобы оспорить вердикт: формулировки в паках бывают такими, что
// буквальное совпадение недостижимо.
func (g *game) checkAnswer(now time.Time) {
	if matchesAnswer(g.cur.q.Answers, g.cur.answerText) {
		g.cur.verdict = proto.VerdictCorrect
		g.resolveAnswer(true, now)
		return
	}

	g.cur.verdict = proto.VerdictWrong
	g.penalize(g.byID[g.cur.answererID])

	// Окно апелляции открывается всегда, даже когда судить её некому:
	// иначе отвечавший видит только списанные очки и не понимает, почему
	// обещанной кнопки нет. Апелляция без судей будет отклонена, но об этом
	// человеку скажут явно.
	g.phase = proto.PhaseDispute
	g.deadline = now.Add(time.Duration(g.settings.AppealMS) * time.Millisecond)
}

// matchesAnswer — точное совпадение без учёта регистра, по любому из
// правильных ответов пака.
//
// Пробелы по краям не в счёт: их приносит и парсер пака, и экранная
// клавиатура телефона, к самому ответу они отношения не имеют.
func matchesAnswer(answers []string, text string) bool {
	got := strings.TrimSpace(text)
	if got == "" {
		return false
	}
	for _, want := range answers {
		if strings.EqualFold(strings.TrimSpace(want), got) {
			return true
		}
	}
	return false
}

func (g *game) cmdDispute(p *participant, now time.Time) *proto.Error {
	if g.phase != proto.PhaseDispute {
		return errf(proto.ErrWrongPhase, "сейчас нечего оспаривать")
	}
	if p.id != g.cur.answererID {
		return errf(proto.ErrForbidden, "оспорить может только отвечавший")
	}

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
	if g.phase != proto.PhaseJudging {
		return errf(proto.ErrWrongPhase, "сейчас нечего судить")
	}
	g.resolveAnswer(c.Accept, now)
	return nil
}

func (g *game) cmdSetBalance(p *participant, c proto.Command) *proto.Error {
	if p.role != proto.RoleHost {
		return errf(proto.ErrForbidden, "баланс правит ведущий")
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
	g.deadline = now.Add(time.Duration(g.settings.BuzzMS) * time.Millisecond)
}

// resolveAnswer закрывает попытку ответа окончательно, без права спора:
// так судит ведущий и так же трактуется молчание в отведённое время.
//
// Верно — стоимость вопроса в плюс и ход к ответившему. Неверно — стоимость
// в минус, баланс может уйти в отрицательные значения, а вопрос остаётся
// открытым для остальных.
func (g *game) resolveAnswer(accept bool, now time.Time) {
	answerer := g.byID[g.cur.answererID]
	if answerer == nil {
		g.startReveal(now)
		return
	}

	if accept {
		g.award(answerer, g.cur.q.Price)
		g.turnID = answerer.id
		g.startReveal(now)
		return
	}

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
			g.turnID = answerer.id
		}
	}

	// В любом случае вопрос закрыт: ради голосования правильный ответ
	// показали всем, дожимать его больше нельзя.
	g.startReveal(now)
}

func (g *game) startReveal(now time.Time) {
	g.phase = proto.PhaseReveal
	g.deadline = now.Add(revealMS * time.Millisecond)
}

// advance возвращает игру к сетке после показа ответа.
func (g *game) advance(now time.Time) {
	g.cur = nil

	if !g.roundDone() {
		g.phase = proto.PhasePick
		g.deadline = time.Time{}
		g.assignTurn()
		return
	}
	if g.roundIdx+1 >= len(g.pack.Rounds) {
		g.finish()
		return
	}
	g.phase = proto.PhaseRoundOver
	g.deadline = now.Add(roundOverMS * time.Millisecond)
}

func (g *game) startRound(now time.Time) {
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
		if !g.cur.wrong[p.id] {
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
