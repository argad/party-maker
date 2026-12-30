package httpapi

import (
	"net/http"
	"os"

	qrcode "github.com/skip2/go-qrcode"
)

// media раздаёт картинки, видео и звук из пака.
//
// Файл ищется по ID в индексе пака, а не по имени из запроса: имя на диске
// придумал парсер, из URL туда не попадает ничего, поэтому и выйти за пределы
// папки комнаты нечем.
//
// Отдаётся через http.ServeContent — он сам обрабатывает Range, без которого
// видео на экране не перематывается.
func (a *API) media(w http.ResponseWriter, r *http.Request) {
	rm, ok := a.ownerRoom(r)
	if !ok {
		// Медиа показывает только экран. Телефонам оно не отдаётся вообще —
		// ни игрокам, ни ведущему.
		http.Error(w, "нет доступа", http.StatusForbidden)
		return
	}

	pack := rm.Pack()
	if pack == nil {
		http.Error(w, "пак не загружен", http.StatusNotFound)
		return
	}
	m, ok := pack.Media[r.PathValue("mediaID")]
	if !ok {
		http.Error(w, "нет такого файла", http.StatusNotFound)
		return
	}

	f, err := os.Open(m.Path)
	if err != nil {
		a.fail(w, http.StatusNotFound, "файл недоступен", err)
		return
	}
	defer f.Close()

	st, err := f.Stat()
	if err != nil {
		a.fail(w, http.StatusInternalServerError, "не удалось прочитать файл", err)
		return
	}

	w.Header().Set("Content-Type", m.ContentType)
	// Пак живёт столько же, сколько комната, а ID внутри неё неизменен.
	w.Header().Set("Cache-Control", "private, max-age=3600")
	http.ServeContent(w, r, m.Name, st.ModTime(), f)
}

func (a *API) speech(w http.ResponseWriter, r *http.Request) {
	rm, ok := a.ownerRoom(r)
	if !ok {
		http.Error(w, "нет доступа", http.StatusForbidden)
		return
	}
	path := rm.SpeechPath(r.PathValue("clip"))
	if path == "" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "audio/wav")
	w.Header().Set("Cache-Control", "private, no-store")
	http.ServeFile(w, r, path)
}

// roomQR отдаёт QR со ссылкой на вход. Показывает его экран, поэтому
// и запрашивает тоже он.
func (a *API) roomQR(w http.ResponseWriter, r *http.Request) {
	rm, ok := a.reg.Get(r.PathValue("code"))
	if !ok {
		http.Error(w, "нет такой комнаты", http.StatusNotFound)
		return
	}

	png, err := qrcode.Encode(a.joinURL(r, rm.Code), qrcode.Medium, 512)
	if err != nil {
		a.fail(w, http.StatusInternalServerError, "не удалось построить QR", err)
		return
	}

	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(png)
}
