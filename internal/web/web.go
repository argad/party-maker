// Package web отдаёт собранный фронт, вшитый в бинарник.
//
// Сборка кладётся сюда командой `npm run build` из папки web. В репозитории
// лежит только .gitkeep: без него go:embed не нашёл бы ни одного файла и
// сборка Go ломалась бы на свежем клоне.
package web

import (
	"embed"
	"io/fs"
	"net/http"
	"strings"
)

//go:embed all:dist
var embedded embed.FS

// Handler отдаёт статику и разворачивает SPA: любой неизвестный путь
// (/, /s/CODE, /r/CODE) получает index.html, а маршрут разбирает уже фронт.
func Handler() http.Handler {
	dist, err := fs.Sub(embedded, "dist")
	if err != nil {
		return http.HandlerFunc(notBuilt)
	}
	if _, err := fs.Stat(dist, "index.html"); err != nil {
		return http.HandlerFunc(notBuilt)
	}

	files := http.FileServerFS(dist)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/")

		if path != "" {
			if st, err := fs.Stat(dist, path); err == nil && !st.IsDir() {
				// Имена файлов сборки содержат хеш содержимого, поэтому
				// их можно кешировать намертво.
				if strings.HasPrefix(path, "assets/") {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				}
				files.ServeHTTP(w, r)
				return
			}
		}

		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		index, err := fs.ReadFile(dist, "index.html")
		if err != nil {
			notBuilt(w, r)
			return
		}
		_, _ = w.Write(index)
	})
}

// notBuilt объясняет, что делать, если бинарник собрали без фронта.
func notBuilt(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(
		"party-maker: бэкенд работает, фронт не собран.\n\n" +
			"Соберите его и пересоберите бинарник:\n" +
			"  cd web && npm install && npm run build\n" +
			"  go build ./cmd/partymaker\n",
	))
}
