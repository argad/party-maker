package room

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math/rand"
	"sync/atomic"
	"time"

	"github.com/argad/party-maker/internal/proto"
	"github.com/argad/party-maker/internal/semantic"
	"github.com/argad/party-maker/internal/siq"
	"github.com/argad/party-maker/internal/tts"
)

// ErrRoomClosed возвращается, когда комнаты уже нет.
var ErrRoomClosed = errors.New("комната закрыта")

// Room — комната и её горутина.
//
// Всё игровое состояние (поле g) трогает только эта горутина. Мьютексов
// внутри нет и быть не должно: если он появился, значит команды пошли мимо
// канала. Единственное исключение — pack: он неизменяем после загрузки,
// поэтому HTTP-обработчик медиа читает его напрямую, не тревожа комнату.
type Room struct {
	speech     narrationJob
	results    chan checkResult
	Code       string
	OwnerToken string
	MediaDir   string

	log     *slog.Logger
	mail    chan envelope
	ctrl    chan func(*Room)
	done    chan struct{}
	onClose func(*Room)

	pack atomic.Pointer[siq.Pack]

	// Ниже — только внутри горутины комнаты.
	g        *game
	conns    map[*Client]*participant
	clientOf map[string]*Client
	timer    *time.Timer
	timerAt  time.Time
	// slow копится во время рассылки и разбирается после: удалять клиента
	// прямо в цикле — значит менять карту, по которой идём.
	slow []*Client
}

// envelope — сообщение от транспорта.
type checkResult struct {
	accepted siq.Credit
	err      error
}

type envelope struct {
	client *Client
	cmd    proto.Command
	detach bool
}

func newRoom(code, mediaDir string, log *slog.Logger, onClose func(*Room), checker *semantic.Checker, engine *tts.Engine) *Room {
	r := &Room{
		Code:       code,
		OwnerToken: newToken(),
		MediaDir:   mediaDir,
		log:        log.With("room", code),
		mail:       make(chan envelope, 64),
		ctrl:       make(chan func(*Room), 8),
		done:       make(chan struct{}),
		onClose:    onClose,
		conns:      make(map[*Client]*participant),
		clientOf:   make(map[string]*Client),
	}
	r.g = newGame(code, r.OwnerToken, rand.New(rand.NewSource(time.Now().UnixNano())), time.Now())
	if engine != nil {
		r.speech.engine = engine
		r.g.resetNarration("", 100)
	}
	ctx, cancel := context.WithCancel(context.Background())
	if checker != nil {
		r.g.beginCheck = func(q siq.Question, text string, allowHalf bool) {
			// Пропущенный вопрос может получить результат уже после выбора следующего.
			results := make(chan checkResult, 1)
			r.results = results
			go func() {
				timeout, stop := context.WithTimeout(ctx, 20*time.Second)
				defer stop()
				accepted, err := checker.Check(timeout, r.log, q, text, allowHalf)
				select {
				case results <- checkResult{accepted, err}:
				case <-ctx.Done():
				}
			}()
		}
	}
	go func() { defer cancel(); r.run() }()
	return r
}

// Done закрывается, когда комната перестала существовать.
func (r *Room) Done() <-chan struct{} { return r.done }

// Pack — разобранный пак или nil. Неизменяем после загрузки.
func (r *Room) Pack() *siq.Pack { return r.pack.Load() }

// Submit передаёт команду клиента в комнату. Не блокируется дольше, чем
// нужно, чтобы положить сообщение в очередь.
func (r *Room) Submit(c *Client, cmd proto.Command) {
	select {
	case r.mail <- envelope{client: c, cmd: cmd}:
	case <-r.done:
	}
}

// Detach сообщает, что соединение оборвалось.
func (r *Room) Detach(c *Client) {
	select {
	case r.mail <- envelope{client: c, detach: true}:
	case <-r.done:
	}
}

// SetPack отдаёт комнате разобранный пак и открывает лобби.
func (r *Room) SetPack(p *siq.Pack) error {
	res := make(chan error, 1)
	if err := r.control(func(rr *Room) {
		if e := rr.g.setPack(p); e != nil {
			res <- errors.New(e.Message)
			return
		}
		rr.pack.Store(p)
		res <- nil
	}); err != nil {
		return err
	}
	return <-res
}

// Close закрывает комнату снаружи (остановка сервера).
func (r *Room) Close(reason string) {
	_ = r.control(func(rr *Room) { rr.g.close(reason) })
}

func (r *Room) control(fn func(*Room)) error {
	select {
	case r.ctrl <- fn:
		return nil
	case <-r.done:
		return ErrRoomClosed
	}
}

func (r *Room) run() {
	defer close(r.done)

	for {
		var fire <-chan time.Time
		if r.timer != nil {
			fire = r.timer.C
		}

		results := r.results
		if r.g.paused || r.g.phase != proto.PhaseChecking {
			results = nil
		}
		select {
		case update := <-r.speech.updates:
			r.g.applyNarration(update)
			if r.g.phase != proto.PhaseLobby {
				continue
			}
		case result := <-results:
			if result.err != nil {
				r.g.cur.aiUnavailable = true
			}
			r.g.finishCheck(result.accepted, time.Now())
		case e := <-r.mail:
			r.handle(e, time.Now())
		case fn := <-r.ctrl:
			fn(r)
		case <-fire:
			// Таймер сработал: канал разряжен, взводить его заново будет arm.
			r.timer, r.timerAt = nil, time.Time{}
			r.g.timeout(time.Now())
		}

		r.flush()
		if r.g.closed {
			r.shutdown()
			return
		}
		r.arm()
	}
}

func (r *Room) handle(e envelope, now time.Time) {
	if e.detach {
		r.detachClient(e.client, now)
		return
	}

	p, joined := r.conns[e.client]
	if !joined {
		// До join от клиента принимается ровно одна команда — сам join.
		if e.cmd.T != proto.CmdJoin {
			r.reject(e.client, errf(proto.ErrForbidden, "сначала нужно войти в комнату"))
			return
		}
		r.join(e.client, e.cmd, now)
		return
	}

	if err := r.g.command(p, e.cmd, now); err != nil {
		r.reject(e.client, err)
	}
}

func (r *Room) join(c *Client, cmd proto.Command, now time.Time) {
	p, err := r.g.join(cmd.Token, cmd.Name, cmd.Role, now)
	if err != nil {
		r.reject(c, err)
		c.Close()
		return
	}

	// Второе соединение на то же место вытесняет первое: телефон уснул,
	// человек открыл вкладку заново — старый сокет всё равно мёртв.
	//
	// Вытесненному обязательно объясняем причину: без неё он переподключится
	// тем же токеном и выбьет уже нового, и так до бесконечности.
	if old, ok := r.clientOf[p.id]; ok && old != c {
		delete(r.conns, old)
		r.reject(old, errf(proto.ErrReplaced, "вы вошли в эту комнату из другого окна"))
		old.Close()
	}
	r.conns[c] = p
	r.clientOf[p.id] = c

	r.sendTo(c, proto.ServerMsg{
		T: proto.MsgWelcome,
		Welcome: &proto.Welcome{
			PlayerID: p.id,
			Role:     p.role,
			Token:    p.token,
			Room:     r.Code,
		},
	})
	r.log.Info("клиент вошёл", "id", p.id, "role", p.role, "name", p.name)
}

func (r *Room) detachClient(c *Client, now time.Time) {
	p, ok := r.conns[c]
	if !ok {
		c.Close()
		return
	}
	delete(r.conns, c)
	if r.clientOf[p.id] == c {
		delete(r.clientOf, p.id)
		r.g.disconnect(p, now)
	}
	c.Close()
	r.log.Info("клиент отключился", "id", p.id, "role", p.role)
}

// flush рассылает события и свежий снапшот.
//
// События идут первыми: в них лежит факт перехода (кто взял кнопку, на сколько
// изменился баланс), и клиенту удобнее запустить анимацию до того, как он
// применил новое состояние.
func (r *Room) flush() {
	r.syncNarration()
	for _, ev := range r.g.takeEvents() {
		e := ev
		r.broadcast(proto.ServerMsg{T: proto.MsgEvent, Event: &e})
	}
	r.broadcastState()
}

func (r *Room) broadcastState() {
	if len(r.conns) == 0 {
		return
	}
	full := r.g.snapshot(time.Now())

	// В финале участник видит собственную ставку и ответ даже после реконнекта.
	cache := make(map[proto.Role][]byte, 3)
	for c, p := range r.conns {
		if full.Final != nil && p.role == proto.RolePlayer {
			st := full.ProjectFor(p.role, p.id)
			r.deliver(c, mustJSON(proto.ServerMsg{T: proto.MsgState, State: &st}))
			continue
		}
		body, ok := cache[p.role]
		if !ok {
			st := full.Project(p.role)
			body = mustJSON(proto.ServerMsg{T: proto.MsgState, State: &st})
			cache[p.role] = body
		}
		r.deliver(c, body)
	}
	r.dropSlow()
}

func (r *Room) broadcast(msg proto.ServerMsg) {
	body := mustJSON(msg)
	for c := range r.conns {
		r.deliver(c, body)
	}
	r.dropSlow()
}

func (r *Room) sendTo(c *Client, msg proto.ServerMsg) {
	r.deliver(c, mustJSON(msg))
	r.dropSlow()
}

func (r *Room) reject(c *Client, e *proto.Error) {
	r.deliver(c, mustJSON(proto.ServerMsg{T: proto.MsgError, Error: e}))
	r.dropSlow()
}

func (r *Room) deliver(c *Client, body []byte) {
	if c.trySend(body) {
		return
	}
	r.slow = append(r.slow, c)
}

func (r *Room) dropSlow() {
	if len(r.slow) == 0 {
		return
	}
	now := time.Now()
	for _, c := range r.slow {
		r.log.Warn("клиент не разгребает очередь, отключаем")
		r.detachClient(c, now)
	}
	r.slow = r.slow[:0]
}

func (r *Room) shutdown() {
	for c := range r.conns {
		delete(r.conns, c)
		c.Close()
	}
	if r.timer != nil {
		r.timer.Stop()
		r.timer = nil
	}
	r.onClose(r)
	r.log.Info("комната закрыта")
}

// arm держит один-единственный таймер в соответствии с дедлайном автомата.
func (r *Room) arm() {
	next := r.g.nextTimeout()
	if next.Equal(r.timerAt) {
		return
	}
	if r.timer != nil {
		r.timer.Stop()
		r.timer = nil
	}
	r.timerAt = next
	if next.IsZero() {
		return
	}
	d := time.Until(next)
	if d < 0 {
		d = 0
	}
	r.timer = time.NewTimer(d)
}

func mustJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		// Структуры протокола сериализуемы по построению; если нет — это
		// ошибка программиста, а не среды.
		panic("не удалось сериализовать сообщение: " + err.Error())
	}
	return b
}
