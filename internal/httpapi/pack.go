package httpapi

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"

	"github.com/argad/party-maker/internal/siq"
)

// uploadPack принимает .siq телом запроса.
//
// Тело сырое, а не multipart: пак весит десятки-сотни мегабайт, и его надо
// лить потоком в файл, а не собирать в памяти. На клиенте это одна строчка —
// fetch(url, {method: "POST", body: file}).
//
// Разбор синхронный: если пак непригоден, об этом надо узнать сейчас,
// а не посреди партии.
func (a *API) uploadPack(w http.ResponseWriter, r *http.Request) {
	rm, ok := a.ownerRoom(r)
	if !ok {
		a.fail(w, http.StatusForbidden, "пак загружает экран своей комнаты", nil)
		return
	}
	defer r.Body.Close()

	// Отказываем до того, как примем гигабайты: браузер шлёт длину заранее.
	limit := a.opts.MaxPackBytes
	if limit > 0 {
		if r.ContentLength > limit {
			a.fail(w, http.StatusRequestEntityTooLarge, tooBig(limit), nil)
			return
		}
		// Заголовку верить нельзя, поэтому режем и сам поток.
		r.Body = http.MaxBytesReader(w, r.Body, limit)
	}

	tmp := filepath.Join(rm.MediaDir, "upload.siq")
	size, err := spill(r.Body, tmp)
	if err != nil {
		// Недокачанный файл на диске не нужен ни при какой ошибке.
		os.Remove(tmp)

		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			a.fail(w, http.StatusRequestEntityTooLarge, tooBig(limit), nil)
			return
		}
		a.fail(w, http.StatusInternalServerError, "не удалось принять файл", err)
		return
	}
	// Исходник нужен только на время разбора: медиа из него уже распаковано.
	defer os.Remove(tmp)

	if size == 0 {
		a.fail(w, http.StatusBadRequest, "пустой файл", nil)
		return
	}

	pack, err := siq.Open(tmp, rm.MediaDir)
	if err != nil {
		a.fail(w, http.StatusBadRequest, "не удалось разобрать пак: "+err.Error(), nil)
		return
	}
	if err := rm.SetPack(pack); err != nil {
		a.fail(w, http.StatusConflict, err.Error(), nil)
		return
	}

	a.log.Info("пак загружен",
		"room", rm.Code,
		"name", pack.Name,
		"rounds", len(pack.Rounds),
		"questions", pack.QuestionCount(),
		"media", len(pack.Media),
		"warnings", len(pack.Warnings),
	)

	writeJSON(w, http.StatusOK, map[string]any{
		"name":      pack.Name,
		"rounds":    len(pack.Rounds),
		"hasFinal":  pack.Final != nil,
		"themes":    pack.ThemeCount(),
		"questions": pack.QuestionCount(),
		"media":     len(pack.Media),
		"warnings":  pack.Warnings,
	})
}

func tooBig(limit int64) string {
	return fmt.Sprintf("пак больше %d МБ, столько сервер не принимает", limit/(1<<20))
}

// spill переливает тело запроса в файл, не держа его в памяти.
func spill(src io.Reader, dst string) (int64, error) {
	f, err := os.Create(dst)
	if err != nil {
		return 0, err
	}
	defer f.Close()

	n, err := io.Copy(f, src)
	if err != nil {
		return n, err
	}
	return n, f.Close()
}
