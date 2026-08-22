package httpapi

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/argad/party-maker/internal/proto"
	"github.com/argad/party-maker/internal/room"
)

// Защиты публичного сервера: без них любой желающий забивает диск паком
// на гигабайт или циклом из одной строчки.

// newServer поднимает сервер без фикстуры пака — эти тесты в ней не нуждаются.
func newServer(t *testing.T, opts Options, maxRooms int) (*httptest.Server, *http.Client) {
	t.Helper()

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	reg := room.NewRegistry(t.TempDir(), maxRooms, log)
	srv := httptest.NewServer(New(reg, opts, log).Routes())
	t.Cleanup(func() {
		srv.Close()
		reg.CloseAll(proto.ReasonShutdown)
	})

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("cookiejar: %v", err)
	}
	return srv, &http.Client{Jar: jar, Timeout: 30 * time.Second}
}

func createRoomAt(t *testing.T, srv *httptest.Server, c *http.Client) (int, string) {
	t.Helper()

	resp, err := c.Post(srv.URL+"/api/rooms", "", nil)
	if err != nil {
		t.Fatalf("POST /api/rooms: %v", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(body)
}

func TestRoomRateLimit(t *testing.T) {
	srv, c := newServer(t, Options{}, 0)

	for i := 0; i < roomBurst; i++ {
		if code, body := createRoomAt(t, srv, c); code != http.StatusOK {
			t.Fatalf("комната %d: статус %d, тело %s", i+1, code, body)
		}
	}

	code, _ := createRoomAt(t, srv, c)
	if code != http.StatusTooManyRequests {
		t.Errorf("статус после исчерпания запаса = %d, ожидался %d", code, http.StatusTooManyRequests)
	}
}

// Запас должен восстанавливаться со временем, иначе адрес блокируется навсегда.
func TestLimiterRefills(t *testing.T) {
	l := newLimiter(1, time.Minute)
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

	if !l.allow("ip", now) {
		t.Fatal("первый запрос отклонён")
	}
	if l.allow("ip", now) {
		t.Fatal("второй запрос подряд разрешён, запас всего один")
	}
	if !l.allow("ip", now.Add(time.Minute)) {
		t.Error("через минуту запас не восстановился")
	}
}

// За обратным прокси все запросы приходят с локального адреса, и без доверия
// к заголовку весь мир оказался бы в одной корзине.
func TestClientIPBehindProxy(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/api/rooms", nil)
	r.RemoteAddr = "127.0.0.1:5555"
	r.Header.Set("X-Forwarded-For", "203.0.113.7, 10.0.0.1")

	if got := clientIP(r, true); got != "203.0.113.7" {
		t.Errorf("с доверием прокси адрес = %q, ожидался %q", got, "203.0.113.7")
	}
	// Без флага заголовку верить нельзя: он подделывается.
	if got := clientIP(r, false); got != "127.0.0.1" {
		t.Errorf("без доверия прокси адрес = %q, ожидался %q", got, "127.0.0.1")
	}
}

func TestMaxRooms(t *testing.T) {
	srv, c := newServer(t, Options{}, 2)

	for i := 0; i < 2; i++ {
		if code, body := createRoomAt(t, srv, c); code != http.StatusOK {
			t.Fatalf("комната %d: статус %d, тело %s", i+1, code, body)
		}
	}

	code, _ := createRoomAt(t, srv, c)
	if code != http.StatusServiceUnavailable {
		t.Errorf("статус сверх потолка = %d, ожидался %d", code, http.StatusServiceUnavailable)
	}
}

func TestPackTooLarge(t *testing.T) {
	const limit = 1 << 10
	srv, c := newServer(t, Options{MaxPackBytes: limit}, 0)

	if code, body := createRoomAt(t, srv, c); code != http.StatusOK {
		t.Fatalf("создание комнаты: статус %d, тело %s", code, body)
	}
	// Код комнаты нужен только для адреса; берём его из cookie.
	var code string
	for _, ck := range c.Jar.Cookies(mustURL(t, srv.URL)) {
		if name, ok := strings.CutPrefix(ck.Name, "pm_screen_"); ok {
			code = name
		}
	}
	if code == "" {
		t.Fatal("cookie владельца не выставлена")
	}

	big := bytes.Repeat([]byte("x"), limit*4)
	url := srv.URL + "/api/rooms/" + code + "/pack"

	// С известной длиной отказ приходит сразу, не приняв тело.
	resp, err := c.Post(url, "application/octet-stream", bytes.NewReader(big))
	if err != nil {
		t.Fatalf("POST с Content-Length: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Errorf("статус = %d, ожидался %d", resp.StatusCode, http.StatusRequestEntityTooLarge)
	}

	// Без длины отрезать должен уже сам поток: заголовку верить нельзя.
	resp2, err := c.Post(url, "application/octet-stream", struct{ io.Reader }{bytes.NewReader(big)})
	if err != nil {
		t.Fatalf("POST без Content-Length: %v", err)
	}
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusRequestEntityTooLarge {
		t.Errorf("статус без Content-Length = %d, ожидался %d", resp2.StatusCode, http.StatusRequestEntityTooLarge)
	}
}

// Cookie с токеном владельца должна становиться Secure за TLS — и не должна
// на голом http, иначе браузер её выбросит и экран потеряет своё же медиа.
func TestOwnerCookieSecureBehindTLS(t *testing.T) {
	srv, _ := newServer(t, Options{}, 0)

	plain := doCreate(t, srv, nil)
	if plain.Secure {
		t.Error("на http cookie помечена Secure — браузер её выбросит")
	}

	behindTLS := doCreate(t, srv, http.Header{"X-Forwarded-Proto": []string{"https"}})
	if !behindTLS.Secure {
		t.Error("за TLS cookie не помечена Secure")
	}
}

func doCreate(t *testing.T, srv *httptest.Server, header http.Header) *http.Cookie {
	t.Helper()

	req, err := http.NewRequest(http.MethodPost, srv.URL+"/api/rooms", nil)
	if err != nil {
		t.Fatalf("запрос: %v", err)
	}
	for k, vs := range header {
		req.Header[k] = vs
	}

	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatalf("POST: %v", err)
	}
	defer resp.Body.Close()

	for _, ck := range resp.Cookies() {
		if strings.HasPrefix(ck.Name, "pm_screen_") {
			return ck
		}
	}
	t.Fatal("cookie владельца не выставлена")
	return nil
}

func mustURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("разбор адреса %q: %v", raw, err)
	}
	return u
}
