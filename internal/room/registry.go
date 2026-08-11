package room

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
)

// Registry — реестр живых комнат.
//
// Единственное место в пакете с мьютексом, и он охраняет только поиск,
// создание и удаление. Внутрь игрового состояния реестр не заглядывает
// и комнаты снаружи не убивает: комната закрывает себя сама и сама
// снимается отсюда.
type Registry struct {
	log     *slog.Logger
	baseDir string

	mu    sync.RWMutex
	rooms map[string]*Room
}

func NewRegistry(baseDir string, log *slog.Logger) *Registry {
	return &Registry{
		log:     log,
		baseDir: baseDir,
		rooms:   make(map[string]*Room),
	}
}

// Create заводит комнату и её горутину.
func (reg *Registry) Create() (*Room, error) {
	reg.mu.Lock()
	defer reg.mu.Unlock()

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

	r := newRoom(code, dir, reg.log, reg.forget)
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
