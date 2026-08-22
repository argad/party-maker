package httpapi

import (
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Создание комнаты ничем не защищено по смыслу: аккаунтов нет, любой
// открывший главную вправе завести игру. На публичном сервере этого хватает,
// чтобы забить диск и память циклом из одной строчки, поэтому частота
// ограничивается по адресу.
//
// Числа подобраны под живой сценарий: за одним домашним NAT сидит вся
// компания, и пара человек могут создать комнаты подряд. Десять подряд —
// это уже не игра.
const (
	roomBurst  = 10
	roomRefill = 15 * time.Second
	// limiterTTL — через сколько бездействия адрес забывается, чтобы карта
	// не росла бесконечно.
	limiterTTL = time.Hour
)

// limiter — корзина токенов на адрес.
type limiter struct {
	burst  float64
	refill time.Duration

	mu      sync.Mutex
	buckets map[string]*bucket
}

type bucket struct {
	tokens float64
	seen   time.Time
}

func newLimiter(burst int, refill time.Duration) *limiter {
	return &limiter{
		burst:   float64(burst),
		refill:  refill,
		buckets: make(map[string]*bucket),
	}
}

// allow списывает токен. false означает «слишком часто».
func (l *limiter) allow(key string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	b, ok := l.buckets[key]
	if !ok {
		b = &bucket{tokens: l.burst, seen: now}
		l.buckets[key] = b
	} else {
		b.tokens += now.Sub(b.seen).Seconds() / l.refill.Seconds()
		if b.tokens > l.burst {
			b.tokens = l.burst
		}
		b.seen = now
	}

	l.sweep(now)

	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

// sweep выбрасывает давно молчащие адреса. Вызывается под тем же замком:
// комнат немного, карта маленькая, отдельная горутина того не стоит.
func (l *limiter) sweep(now time.Time) {
	if len(l.buckets) < 1000 {
		return
	}
	for key, b := range l.buckets {
		if now.Sub(b.seen) > limiterTTL {
			delete(l.buckets, key)
		}
	}
}

// clientIP — по кому считать частоту.
//
// За обратным прокси RemoteAddr всегда локальный, и без доверия к заголовку
// весь мир окажется в одной корзине. Доверять заголовку без спроса тоже
// нельзя — он подделывается, поэтому нужен явный флаг.
func clientIP(r *http.Request, trustProxy bool) string {
	if trustProxy {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			if first, _, ok := strings.Cut(xff, ","); ok {
				return strings.TrimSpace(first)
			}
			return strings.TrimSpace(xff)
		}
		if real := strings.TrimSpace(r.Header.Get("X-Real-Ip")); real != "" {
			return real
		}
	}

	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
