// Команда partymaker — сервер игры.
//
// Один процесс, всё состояние в памяти, паки — во временной папке. Реплик
// нет и в MVP не нужно: комнаты живут в памяти этого процесса, поэтому
// рестарт сервера убивает все партии. Деплой — когда никто не играет.
package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/argad/party-maker/internal/httpapi"
	"github.com/argad/party-maker/internal/proto"
	"github.com/argad/party-maker/internal/room"
	"github.com/argad/party-maker/internal/web"
)

func main() {
	addr := flag.String("addr", envOr("PM_ADDR", ":8080"), "адрес, на котором слушать")
	dataDir := flag.String("data", envOr("PM_DATA", filepath.Join(os.TempDir(), "party-maker")), "папка под распакованные паки")
	baseURL := flag.String("base-url", envOr("PM_BASE_URL", ""), "внешний адрес для ссылок в QR; пусто — брать из запроса")
	debug := flag.Bool("debug", os.Getenv("PM_DEBUG") != "", "подробные логи")
	flag.Parse()

	level := slog.LevelInfo
	if *debug {
		level = slog.LevelDebug
	}
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level}))

	if err := run(*addr, *dataDir, *baseURL, log); err != nil {
		log.Error("сервер остановлен с ошибкой", "err", err)
		os.Exit(1)
	}
}

func run(addr, dataDir, baseURL string, log *slog.Logger) error {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return err
	}

	reg := room.NewRegistry(dataDir, log)
	api := httpapi.New(reg, baseURL, log)

	mux := api.Routes()
	// Всё, что не API, отдаёт фронт: он же разбирает /s/CODE и /r/CODE.
	mux.Handle("GET /", web.Handler())

	srv := &http.Server{
		Addr:    addr,
		Handler: mux,
		// Таймаута на чтение нет намеренно: тело POST /pack — это пак
		// на десятки-сотни мегабайт, лимита на его размер мы не ставим.
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	errc := make(chan error, 1)
	go func() {
		log.Info("сервер запущен", "addr", addr, "data", dataDir)
		errc <- srv.ListenAndServe()
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

	select {
	case err := <-errc:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case sig := <-stop:
		log.Info("останавливаемся", "signal", sig.String())
	}

	// Сначала закрываем комнаты: игроки увидят причину, а распакованные
	// паки уедут с диска.
	reg.CloseAll(proto.ReasonShutdown)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(ctx)
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
