// Package httpapi — HTTP-обвязка: создание комнаты, загрузка пака, QR
// и раздача медиа.
package httpapi

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"

	"github.com/argad/party-maker/internal/room"
	"github.com/argad/party-maker/internal/ws"
)

// API держит реестр комнат и обслуживает всё, что не игра.
type API struct {
	reg *room.Registry
	log *slog.Logger
	// baseURL — адрес, который зашивается в QR. Пусто — собирается из запроса.
	baseURL string
}

func New(reg *room.Registry, baseURL string, log *slog.Logger) *API {
	return &API{reg: reg, log: log, baseURL: strings.TrimSuffix(baseURL, "/")}
}

func (a *API) Routes() *http.ServeMux {
	mux := http.NewServeMux()

	mux.HandleFunc("POST /api/rooms", a.createRoom)
	mux.HandleFunc("POST /api/rooms/{code}/pack", a.uploadPack)
	mux.HandleFunc("GET /api/rooms/{code}/qr.png", a.roomQR)
	mux.HandleFunc("GET /media/{code}/{mediaID}", a.media)
	mux.HandleFunc("GET /ws", ws.Handler(a.reg, a.log))

	return mux
}

// cookieName — токен владельца комнаты кладётся в cookie, а не в URL:
// картинки и видео запрашивает тег <img>/<video>, заголовок к ним
// не приделать, а токен в адресе осядет в логах прокси.
func cookieName(code string) string { return "pm_screen_" + code }

func (a *API) createRoom(w http.ResponseWriter, r *http.Request) {
	rm, err := a.reg.Create()
	if err != nil {
		a.fail(w, http.StatusInternalServerError, "не удалось создать комнату", err)
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     cookieName(rm.Code),
		Value:    rm.OwnerToken,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})

	writeJSON(w, http.StatusOK, map[string]any{
		"code":       rm.Code,
		"ownerToken": rm.OwnerToken,
		"joinUrl":    a.joinURL(r, rm.Code),
	})
}

// joinURL — ссылка, которую видит игрок в QR-коде.
func (a *API) joinURL(r *http.Request, code string) string {
	base := a.baseURL
	if base == "" {
		scheme := "https"
		// За прокси схему знает только он; локально живём по http.
		if r.TLS == nil && r.Header.Get("X-Forwarded-Proto") == "" {
			scheme = "http"
		} else if p := r.Header.Get("X-Forwarded-Proto"); p != "" {
			scheme = p
		}
		base = scheme + "://" + r.Host
	}
	return base + "/r/" + code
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
