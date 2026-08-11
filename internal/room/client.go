package room

import "sync"

// outBuffer — глубина очереди на клиента. Переполнилась — клиент считается
// тормозящим и отключается. Комната не имеет права ждать чей-то сокет.
const outBuffer = 32

// Client — соединение с точки зрения комнаты. Всё, что знает о нём игровая
// логика: куда писать и как понять, что писать больше некуда.
//
// Транспорт (пакет ws) читает Out() и пишет в сокет. Кто этот клиент —
// известно комнате, не клиенту: роль и место в игре живут в participant.
type Client struct {
	out  chan []byte
	done chan struct{}
	once sync.Once
}

func NewClient() *Client {
	return &Client{
		out:  make(chan []byte, outBuffer),
		done: make(chan struct{}),
	}
}

// Out — очередь исходящих сообщений. Закрывается вместе с клиентом.
func (c *Client) Out() <-chan []byte { return c.out }

// Done закрывается, когда комната отпустила клиента.
func (c *Client) Done() <-chan struct{} { return c.done }

// Close идемпотентен: его зовут и комната, и транспорт при обрыве.
func (c *Client) Close() {
	c.once.Do(func() { close(c.done) })
}

// trySend кладёт сообщение в очередь, не блокируясь. false означает, что
// клиент не разгребает свою очередь и его надо отцепить.
func (c *Client) trySend(b []byte) bool {
	select {
	case <-c.done:
		return false
	case c.out <- b:
		return true
	default:
		return false
	}
}
