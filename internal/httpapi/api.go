// Package httpapi — HTTP-обвязка: создание комнаты, загрузка пака, QR
// и раздача медиа.
package httpapi

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/argad/party-maker/internal/room"
	"github.com/argad/party-maker/internal/ws"
)

// Options — то, что зависит от того, где сервер стоит.
type Options struct {
	// BaseURL — внешний адрес, который зашивается в QR. Пусто — собирается
	// из запроса.
	BaseURL string
	// MaxPackBytes — предел на размер загружаемого пака. Ноль снимает предел
	// и годится только для своего сервера в локальной сети.
	MaxPackBytes int64
	// TrustProxy разрешает верить X-Forwarded-For. Включать только за своим
	// обратным прокси: заголовок подделывается.
	TrustProxy bool
}

// API держит реестр комнат и обслуживает всё, что не игра.
type API struct {
	reg  *room.Registry
	log  *slog.Logger
	opts Options
	// rooms ограничивает частоту создания комнат по адресу.
	rooms *limiter
	lanIP string
}

func New(reg *room.Registry, opts Options, log *slog.Logger) *API {
	opts.BaseURL = strings.TrimSuffix(opts.BaseURL, "/")
	return &API{
		reg:   reg,
		log:   log,
		opts:  opts,
		lanIP: privateIPv4(),
		rooms: newLimiter(roomBurst, roomRefill),
	}
}

func (a *API) Routes() *http.ServeMux {
	mux := http.NewServeMux()

	mux.HandleFunc("POST /api/rooms", a.createRoom)
	mux.HandleFunc("POST /api/rooms/{code}/pack", a.uploadPack)
	mux.HandleFunc("GET /api/rooms/{code}/qr.png", a.roomQR)
	mux.HandleFunc("GET /media/{code}/{mediaID}", a.media)
	mux.HandleFunc("GET /media/{code}/speech/{clip}", a.speech)
	mux.HandleFunc("GET /ws", ws.Handler(a.reg, a.log))

	return mux
}

// cookieName — токен владельца комнаты кладётся в cookie, а не в URL:
// картинки и видео запрашивает тег <img>/<video>, заголовок к ним
// не приделать, а токен в адресе осядет в логах прокси.
func cookieName(code string) string { return "pm_screen_" + code }

func (a *API) createRoom(w http.ResponseWriter, r *http.Request) {
	if !a.rooms.allow(clientIP(r, a.opts.TrustProxy), time.Now()) {
		a.fail(w, http.StatusTooManyRequests, "слишком часто создаются комнаты, подождите немного", nil)
		return
	}

	rm, err := a.reg.Create()
	if err != nil {
		if errors.Is(err, room.ErrTooManyRooms) {
			a.fail(w, http.StatusServiceUnavailable, "сервер занят: слишком много комнат, попробуйте позже", nil)
			return
		}
		a.fail(w, http.StatusInternalServerError, "не удалось создать комнату", err)
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     cookieName(rm.Code),
		Value:    rm.OwnerToken,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		// Только по HTTPS: на голом http браузер такую cookie выбросит,
		// и экран потеряет доступ к своему же медиа.
		Secure: isSecure(r),
	})

	writeJSON(w, http.StatusOK, map[string]any{
		"code":       rm.Code,
		"ownerToken": rm.OwnerToken,
		"joinUrl":    a.joinURL(r, rm.Code),
	})
}

// joinURL — ссылка, которую видит игрок в QR-коде.
func (a *API) joinURL(r *http.Request, code string) string {
	base := a.opts.BaseURL
	if base == "" {
		scheme := "http"
		if isSecure(r) {
			scheme = "https"
		}
		host := r.Host
		address := url.URL{Host: host}
		name := strings.TrimSuffix(address.Hostname(), ".")
		if a.lanIP != "" && (strings.EqualFold(name, "localhost") || net.ParseIP(name).IsLoopback()) {
			host = a.lanIP
			if port := address.Port(); port != "" {
				host = net.JoinHostPort(host, port)
			}
		}
		base = scheme + "://" + host
	}
	return base + "/r/" + code
}

// privateIPv4 selects a LAN address for invitations opened on the same machine.
func privateIPv4() string {
	ifaces, _ := net.Interfaces()
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, _ := iface.Addrs()
		for _, addr := range addrs {
			ip, _, err := net.ParseCIDR(addr.String())
			if err == nil && ip.To4() != nil && ip.IsPrivate() {
				return ip.String()
			}
		}
	}
	return ""
}

// isSecure — пришёл ли запрос по HTTPS. За обратным прокси TLS терминирует
// он, поэтому смотрим ещё и на заголовок.
func isSecure(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	return strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

// ownerRoom находит комнату и проверяет, что запрос пришёл от её экрана.
func (a *API) ownerRoom(r *http.Request) (*room.Room, bool) {
	rm, ok := a.reg.Get(r.PathValue("code"))
	if !ok {
		return nil, false
	}

	token := ""
	if c, err := r.Cookie(cookieName(rm.Code)); err == nil {
		token = c.Value
	}
	if token == "" {
		token = r.Header.Get("X-Owner-Token")
	}
	if token == "" || token != rm.OwnerToken {
		return nil, false
	}
	return rm, true
}

func (a *API) fail(w http.ResponseWriter, status int, msg string, err error) {
	if err != nil {
		a.log.Error(msg, "err", err)
	}
	writeJSON(w, status, map[string]string{"error": msg})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
