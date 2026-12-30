package room

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/argad/party-maker/internal/semantic"
	"github.com/argad/party-maker/internal/tts"
)

// Registry — реестр живых комнат.
//
// Единственное место в пакете с мьютексом, и он охраняет только поиск,
// создание и удаление. Внутрь игрового состояния реестр не заглядывает
// и комнаты снаружи не убивает: комната закрывает себя сама и сама
// снимается отсюда.
type Registry struct {
	// Checker is configured before the registry starts serving rooms.
	Checker *semantic.Checker
	Speech  *tts.Engine
	log     *slog.Logger
	baseDir string
	// maxRooms — потолок на весь сервер. Каждая комната держит горутину
	// и распакованный пак на диске, поэтому предел нужен даже при защите
	// по адресу: адресов много, диск один.
	maxRooms int

	mu    sync.RWMutex
	rooms map[string]*Room
}

// ErrTooManyRooms возвращается, когда сервер уже держит предельное число комнат.
var ErrTooManyRooms = errors.New("слишком много открытых комнат")

// NewRegistry создаёт реестр. maxRooms <= 0 снимает потолок.
func NewRegistry(baseDir string, maxRooms int, log *slog.Logger) *Registry {
	return &Registry{
		log:      log,
		baseDir:  baseDir,
		maxRooms: maxRooms,
		rooms:    make(map[string]*Room),
	}
}

// Create заводит комнату и её горутину.
func (reg *Registry) Create() (*Room, error) {
	reg.mu.Lock()
	defer reg.mu.Unlock()

	if reg.maxRooms > 0 && len(reg.rooms) >= reg.maxRooms {
		return nil, ErrTooManyRooms
	}

	code, err := reg.freeCode()
	if err != nil {
		return nil, err
	}

	// Своя папка на комнату: пак живёт столько же, сколько комната,
	// и удаляется вместе с ней.
	dir := filepath.Join(reg.baseDir, code)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("создать папку комнаты: %w", err)
	}

	r := newRoom(code, dir, reg.log, reg.forget, reg.Checker, reg.Speech)
	reg.rooms[code] = r
	reg.log.Info("комната создана", "room", code)
	return r, nil
}

func (reg *Registry) freeCode() (string, error) {
	for i := 0; i < 100; i++ {
		code := newCode()
		if _, busy := reg.rooms[code]; !busy {
			return code, nil
		}
	}
	return "", fmt.Errorf("не удалось подобрать свободный код комнаты")
}

func (reg *Registry) Get(code string) (*Room, bool) {
	reg.mu.RLock()
	defer reg.mu.RUnlock()
	r, ok := reg.rooms[code]
	return r, ok
}

func (reg *Registry) Len() int {
	reg.mu.RLock()
	defer reg.mu.RUnlock()
	return len(reg.rooms)
}

// forget вызывается комнатой из её собственной горутины при закрытии.
func (reg *Registry) forget(r *Room) {
	reg.mu.Lock()
	if reg.rooms[r.Code] == r {
		delete(reg.rooms, r.Code)
	}
	reg.mu.Unlock()

	// Распакованный пак переживать комнату не должен.
	if err := os.RemoveAll(r.MediaDir); err != nil {
		reg.log.Error("не удалось удалить папку комнаты", "room", r.Code, "err", err)
	}
}

// CloseAll гасит все комнаты — например, при остановке сервера.
func (reg *Registry) CloseAll(reason string) {
	reg.mu.RLock()
	rooms := make([]*Room, 0, len(reg.rooms))
	for _, r := range reg.rooms {
		rooms = append(rooms, r)
	}
	reg.mu.RUnlock()

	for _, r := range rooms {
		r.Close(reason)
		<-r.Done()
	}
}

// CleanStale выметает папки комнат, оставшиеся от прошлого запуска.
//
// Комната убирает за собой сама, но только при штатном закрытии. После
// падения, OOM или перезагрузки машины распакованные паки остаются лежать
// навсегда — а это десятки мегабайт на каждую партию.
//
// Удаляются только имена, похожие на коды комнат: папка данных может быть
// общей, и выносить из неё всё подряд нельзя.
func CleanStale(baseDir string, log *slog.Logger) {
	entries, err := os.ReadDir(baseDir)
	if err != nil {
		if !os.IsNotExist(err) {
			log.Error("не удалось прочитать папку данных", "dir", baseDir, "err", err)
		}
		return
	}

	var removed int
	for _, e := range entries {
		if !e.IsDir() || !looksLikeCode(e.Name()) {
			continue
		}
		if err := os.RemoveAll(filepath.Join(baseDir, e.Name())); err != nil {
			log.Error("не удалось удалить папку комнаты", "dir", e.Name(), "err", err)
			continue
		}
		removed++
	}

	if removed > 0 {
		log.Info("убраны папки комнат от прошлого запуска", "count", removed)
	}
}

func looksLikeCode(name string) bool {
	if len(name) != codeLen {
		return false
	}
	for _, r := range name {
		if !strings.ContainsRune(codeAlphabet, r) {
			return false
		}
	}
	return true
}
