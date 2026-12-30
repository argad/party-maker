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
	"strconv"
	"syscall"
	"time"

	"github.com/argad/party-maker/internal/httpapi"
	"github.com/argad/party-maker/internal/proto"
	"github.com/argad/party-maker/internal/room"
	"github.com/argad/party-maker/internal/semantic"
	"github.com/argad/party-maker/internal/tts"
	"github.com/argad/party-maker/internal/web"
)

func main() {
	addr := flag.String("addr", envOr("PM_ADDR", ":8080"), "адрес, на котором слушать")
	dataDir := flag.String("data", envOr("PM_DATA", filepath.Join(os.TempDir(), "party-maker")), "папка под распакованные паки")
	baseURL := flag.String("base-url", envOr("PM_BASE_URL", ""), "внешний адрес для ссылок в QR; пусто — брать из запроса")
	maxPack := flag.Int64("max-pack", envInt("PM_MAX_PACK", 300), "предел на размер пака в МБ; 0 — без предела")
	maxRooms := flag.Int("max-rooms", int(envInt("PM_MAX_ROOMS", 200)), "сколько комнат держать одновременно; 0 — без предела")
	trustProxy := flag.Bool("trust-proxy", os.Getenv("PM_TRUST_PROXY") != "", "верить X-Forwarded-For; включать только за своим прокси")
	debug := flag.Bool("debug", os.Getenv("PM_DEBUG") != "", "подробные логи")
	provider := flag.String("ai-provider", envOr("PM_AI_PROVIDER", "ollama"), "провайдер проверки ответов (ollama или openrouter)")
	model := flag.String("ai-model", os.Getenv("PM_AI_MODEL"), "модель для проверки ответов (пусто — проверка отключена)")
	ttsDir := flag.String("tts-dir", os.Getenv("PM_TTS_DIR"), "каталог проекта с tts/worker.py и .tts (пусто — без озвучки)")
	flag.Parse()

	level := slog.LevelInfo
	if *debug {
		level = slog.LevelDebug
	}
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level}))

	cfg := config{
		ttsDir:   *ttsDir,
		provider: *provider,
		model:    *model,
		addr:     *addr,
		dataDir:  *dataDir,
		maxRooms: *maxRooms,
		api: httpapi.Options{
			BaseURL:      *baseURL,
			MaxPackBytes: *maxPack * (1 << 20),
			TrustProxy:   *trustProxy,
		},
	}

	if err := run(cfg, log); err != nil {
		log.Error("сервер остановлен с ошибкой", "err", err)
		os.Exit(1)
	}
}

type config struct {
	ttsDir   string
	provider string
	model    string
	addr     string
	dataDir  string
	maxRooms int
	api      httpapi.Options
}

func run(cfg config, log *slog.Logger) error {
	checker, err := semantic.New(cfg.provider, cfg.model, os.Getenv("OPENROUTER_API_KEY"), os.Getenv("PM_OPENROUTER_PROXY"))
	if err != nil {
		return err
	}
	if checker != nil {
		log.Info("включена проверка ответов", "provider", cfg.provider, "model", cfg.model)
	}
	if err := os.MkdirAll(cfg.dataDir, 0o755); err != nil {
		return err
	}
	// После падения или перезагрузки распакованные паки остаются на диске:
	// комната успевает убрать за собой только при штатном закрытии.
	room.CleanStale(cfg.dataDir, log)

	reg := room.NewRegistry(cfg.dataDir, cfg.maxRooms, log)
	reg.Checker = checker
	if cfg.ttsDir != "" {
		reg.Speech, err = tts.New(cfg.ttsDir, log)
		if err != nil {
			return err
		}
		defer reg.Speech.Close()
		log.Info("доступна локальная озвучка Qwen3-TTS", "dir", cfg.ttsDir)
	}
	api := httpapi.New(reg, cfg.api, log)

	mux := api.Routes()
	// Всё, что не API, отдаёт фронт: он же разбирает /s/CODE и /r/CODE.
	mux.Handle("GET /", web.Handler())

	srv := &http.Server{
		Addr:    cfg.addr,
		Handler: mux,
		// Таймаута на чтение целиком нет намеренно: тело POST /pack — это
		// пак на десятки-сотни мегабайт, и на медленном аплинке он льётся
		// минутами. Размер ограничен отдельно, флагом -max-pack.
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	errc := make(chan error, 1)
	go func() {
		log.Info("сервер запущен",
			"addr", cfg.addr,
			"data", cfg.dataDir,
			"maxPackMB", cfg.api.MaxPackBytes/(1<<20),
			"maxRooms", cfg.maxRooms,
			"trustProxy", cfg.api.TrustProxy,
		)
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

func envInt(key string, def int64) int64 {
	v, err := strconv.ParseInt(os.Getenv(key), 10, 64)
	if err != nil {
		return def
	}
	return v
}
