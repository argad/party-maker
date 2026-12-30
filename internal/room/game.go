package room

import (
	"fmt"
	"math/rand"
	"time"

	"github.com/argad/party-maker/internal/proto"
	"github.com/argad/party-maker/internal/siq"
	"github.com/argad/party-maker/internal/tts"
)

// Минимальное время показа ответа без апелляции.
const revealMS = 6000

// Сколько показывается заставка окончания раунда.
const roundOverMS = 5000

// screenGrace — сколько комната ждёт возврата экрана, прежде чем закрыться.
const screenGrace = time.Minute

// participant — место в комнате. Переживает разрыв соединения: игрок
// возвращается по токену на своё место, с прежним именем и балансом.
type participant struct {
	id        string
	token     string
	name      string
	role      proto.Role
	score     int
	connected bool
}

// currentQuestion — открытый вопрос.
type currentQuestion struct {
	themeIdx, questionIdx int
	themeName             string
	q                     siq.Question
	speech                tts.Clip
	playbackID            int // ненулевой, пока ждём окончания медиа вопроса или ответа

	answererID    string
	answerText    string
	aiUnavailable bool
	// verdict — итог сверки введённого ответа с паком.
	verdict proto.Verdict
	// disputed — отвечающий оспорил вердикт и вынес его на голосование.
	disputed bool
	// wrong — кто уже ответил неверно: второй раз кнопку они не жмут.
	wrong  map[string]bool
	passed map[string]bool
	// rejected хранит отклонённые ответы. Пустая строка означает устный ответ.
	rejected map[string]string
	// votes — голоса по апелляции, playerID → согласен.
	votes map[string]bool
}

// game — конечный автомат комнаты.
//
// Время здесь всегда приходит параметром, а не берётся из time.Now(): автомат
// обязан тестироваться без сети и без реального времени. Горутина комнаты
// (см. room.go) — тонкая обёртка, которая подставляет настоящие часы.
//
// Ни одно поле не защищено мьютексом: у game один владелец — горутина комнаты.
type game struct {
	beginCheck func(siq.Question, string, bool)
	code       string
	ownerToken string
	rnd        *rand.Rand

	phase     proto.Phase
	settings  proto.Settings
	narration *proto.Narration
	clips     map[string]tts.Clip
	pack      *siq.Pack

	screen         *participant
	host           *participant
	players        []*participant
	byID           map[string]*participant
	byToken        map[string]*participant
	nextID         int
	nextPlaybackID int

	roundIdx int
	// taken — сыгранные клетки текущего раунда: тема × вопрос.
	taken  [][]bool
	turnID string
	cur    *currentQuestion
	final  *finalRound

	// deadline — конец текущей фазы. Ноль означает «фаза без таймера».
	deadline time.Time
	// remaining хранит остаток фазы, пока комната на паузе.
	remaining time.Duration

	paused        bool
	pauseDeadline time.Time

	closed bool
	events []proto.Event
}

func newGame(code, ownerToken string, rnd *rand.Rand, now time.Time) *game {
	return &game{
		code:       code,
		ownerToken: ownerToken,
		rnd:        rnd,
		phase:      proto.PhaseSetup,
		settings:   proto.DefaultSettings(),
		byID:       make(map[string]*participant),
		byToken:    make(map[string]*participant),

		// Комната рождается в ожидании своего экрана, и это то же ожидание,
		// что и после его обрыва: не пришёл за минуту — закрываемся.
		// Иначе созданная и брошенная комната висела бы вечно, занимая место
		// в реестре и папку на диске.
		paused:        true,
		pauseDeadline: now.Add(screenGrace),
	}
}

func (g *game) emit(e proto.Event) { g.events = append(g.events, e) }

func (g *game) takeEvents() []proto.Event {
	if len(g.events) == 0 {
		return nil
	}
	out := g.events
	g.events = nil
	return out
}

func errf(code, format string, args ...any) *proto.Error {
	return &proto.Error{Code: code, Message: fmt.Sprintf(format, args...)}
}

// setPack принимает разобранный пак и открывает лобби: с этого момента
// показывается QR и заходят игроки.
func (g *game) setPack(p *siq.Pack) *proto.Error {
	if g.phase != proto.PhaseSetup && g.phase != proto.PhaseLobby {
		return errf(proto.ErrWrongPhase, "пак можно загрузить только до начала игры")
	}
	g.pack = p
	if g.narration != nil {
		g.resetNarration(g.narration.Voice, g.narration.Speed)
	}
	g.roundIdx = 0
	g.resetGrid()
	g.phase = proto.PhaseLobby
	return nil
}

func (g *game) resetGrid() {
	round := g.pack.Rounds[g.roundIdx]
	g.taken = make([][]bool, len(round.Themes))
	for i, th := range round.Themes {
		g.taken[i] = make([]bool, len(th.Questions))
	}
}

// join подключает клиента: новым участником или возвратом по токену.
func (g *game) join(token, name string, role proto.Role, now time.Time) (*participant, *proto.Error) {
	if g.closed {
		return nil, errf(proto.ErrRoomClosed, "комната закрыта")
	}
	if !role.Valid() {
		return nil, errf(proto.ErrBadRequest, "неизвестная роль %q", role)
	}

	// Возврат по токену. Лимит игроков тут не проверяется: участник занимает
	// своё прежнее место, а не новое.
	if token != "" {
		if p, ok := g.byToken[token]; ok {
			p.connected = true
			switch p.role {
			case proto.RoleScreen:
				g.resume(now)
			case proto.RolePlayer:
				// Ход мог остаться ничьим, если в комнате никого не было.
				// Тогда его получает первый вернувшийся.
				if g.phase == proto.PhasePick && g.turnID == "" {
					g.assignTurn()
				}
			}
			return p, nil
		}
	}

	switch role {
	case proto.RoleScreen:
		if token != g.ownerToken {
			return nil, errf(proto.ErrForbidden, "экраном может подключиться только владелец комнаты")
		}
		if g.screen != nil && g.screen.connected {
			return nil, errf(proto.ErrForbidden, "экран уже подключён")
		}
		p := g.newParticipant(g.ownerToken, "Экран", proto.RoleScreen)
		g.screen = p
		g.resume(now)
		return p, nil

	case proto.RoleHost:
		if !g.settings.HasHost {
			return nil, errf(proto.ErrForbidden, "в этой игре ведущий не предусмотрен")
		}
		if g.host != nil && g.host.connected {
			return nil, errf(proto.ErrForbidden, "ведущий уже подключён")
		}
		if err := g.checkName(name, nil); err != nil {
			return nil, err
		}
		p := g.newParticipant(newToken(), name, proto.RoleHost)
		g.host = p
		return p, nil

	default:
		if g.phase != proto.PhaseLobby {
			return nil, errf(proto.ErrWrongPhase, "игра уже идёт, войти новым игроком нельзя")
		}
		if len(g.players) >= proto.MaxPlayers {
			return nil, errf(proto.ErrRoomFull, "в комнате уже %d игроков", proto.MaxPlayers)
		}
		if err := g.checkName(name, nil); err != nil {
			return nil, err
		}
		p := g.newParticipant(newToken(), name, proto.RolePlayer)
		g.players = append(g.players, p)
		return p, nil
	}
}

func (g *game) checkName(name string, self *participant) *proto.Error {
	if name == "" {
		return errf(proto.ErrBadRequest, "нужно указать имя")
	}
	if len([]rune(name)) > 24 {
		return errf(proto.ErrBadRequest, "имя длиннее 24 символов")
	}
	for _, p := range g.byID {
		if p != self && p.role != proto.RoleScreen && p.name == name {
			return errf(proto.ErrTaken, "имя %q уже занято", name)
		}
	}
	return nil
}

func (g *game) newParticipant(token, name string, role proto.Role) *participant {
	g.nextID++
	p := &participant{
		id:        fmt.Sprintf("p%d", g.nextID),
		token:     token,
		name:      name,
		role:      role,
		connected: true,
	}
	g.byID[p.id] = p
	g.byToken[p.token] = p
	return p
}

// disconnect помечает участника отключённым. Место в комнате за ним остаётся.
func (g *game) disconnect(p *participant, now time.Time) {
	p.connected = false

	if p.role == proto.RoleScreen {
		g.pause(now)
		return
	}
	// Ходящий игрок отвалился — ход уходит случайному из подключённых.
	// Вернувшись, он ход обратно не получает.
	if p.role == proto.RolePlayer && g.phase == proto.PhasePick && g.turnID == p.id {
		g.turnID = ""
		g.assignTurn()
	}
}

// pause замораживает комнату: таймеры стоят, состояние цело, у экрана есть
// минута на возврат.
func (g *game) pause(now time.Time) {
	if g.paused {
		return
	}
	g.paused = true
	if !g.deadline.IsZero() {
		g.remaining = g.deadline.Sub(now)
		if g.remaining <= 0 {
			g.remaining = time.Nanosecond
		}
		g.deadline = time.Time{}
	}
	g.pauseDeadline = now.Add(screenGrace)
}

func (g *game) resume(now time.Time) {
	if !g.paused {
		return
	}
	g.paused = false
	g.pauseDeadline = time.Time{}
	if g.remaining > 0 {
		g.deadline = now.Add(g.remaining)
		g.remaining = 0
	}
}

// nextTimeout — ближайший момент, когда автомат надо разбудить.
func (g *game) nextTimeout() time.Time {
	if g.paused {
		return g.pauseDeadline
	}
	return g.deadline
}

// timeout двигает автомат по истечении таймера.
func (g *game) timeout(now time.Time) {
	if g.closed {
		return
	}
	if g.paused {
		if !g.pauseDeadline.IsZero() && !now.Before(g.pauseDeadline) {
			g.close(proto.ReasonScreenGone)
		}
		return
	}
	if g.deadline.IsZero() || now.Before(g.deadline) {
		return
	}
	g.deadline = time.Time{}

	switch g.phase {
	case proto.PhaseFinalEliminate:
		g.removeTheme(g.final.randomTheme(g.rnd), now)
	case proto.PhaseFinalBet:
		g.openFinalQuestion(now)
	case proto.PhaseFinalAnswer:
		g.reviewFinal(now)
	case proto.PhaseFinalJudge:
		g.phase = proto.PhaseChecking
		g.checkAnswer(now)
	case proto.PhaseQuestionShown:
		g.cur.playbackID = 0
		g.cur.speech = tts.Clip{}
		g.openBuzz(now)
	case proto.PhaseBuzzOpen:
		// Кнопку никто не нажал — вопрос сгорает без штрафа.
		g.startReveal(now)
	case proto.PhaseAnswering, proto.PhaseJudging:
		// Не ответил вовремя — то же, что ответил неверно.
		g.resolveAnswer(siq.NoCredit, now)
	case proto.PhaseVoting:
		g.tallyDispute(now)
	case proto.PhaseReveal, proto.PhaseDispute:
		if g.cur.playbackID == 0 {
			g.advance(now)
		} else {
			// Окно апелляции закрывается вовремя, даже если запись ещё идёт.
			g.phase = proto.PhaseReveal
		}
	case proto.PhaseRoundOver:
		g.startRound(now)
	}
}

func (g *game) close(reason string) {
	if g.closed {
		return
	}
	g.closed = true
	g.emit(proto.Event{Kind: proto.EventRoomClosed, Reason: reason})
}
