package room

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/argad/party-maker/internal/proto"
)

// Комната убирает за собой сама, но только при штатном закрытии. После
// падения или перезагрузки машины распакованные паки остаются лежать, и
// подмести их может только следующий запуск.
func TestCleanStaleRemovesRoomDirs(t *testing.T) {
	base := t.TempDir()

	// Похоже на код комнаты — выносим.
	stale := []string{"ABCDEF", "234567", newCode()}
	// Не похоже — не трогаем: папка данных может быть общей.
	// Регистр здесь не проверяется: на Windows "abcdef" и "ABCDEF" —
	// одна и та же папка, и тест ловил бы файловую систему, а не код.
	keep := []string{"packs", "ABCDE", "ABCDEFG", "ABC0EF", "media"}

	for _, name := range append(append([]string{}, stale...), keep...) {
		if err := os.MkdirAll(filepath.Join(base, name, "media"), 0o755); err != nil {
			t.Fatalf("создать %s: %v", name, err)
		}
	}
	// Файл с именем-кодом тоже не наш: удаляем только папки.
	if err := os.WriteFile(filepath.Join(base, "ZZZZZZ"), []byte("x"), 0o600); err != nil {
		t.Fatalf("создать файл: %v", err)
	}

	CleanStale(base, quietLog())

	for _, name := range stale {
		if _, err := os.Stat(filepath.Join(base, name)); !os.IsNotExist(err) {
			t.Errorf("папка комнаты %q осталась", name)
		}
	}
	for _, name := range append(keep, "ZZZZZZ") {
		if _, err := os.Stat(filepath.Join(base, name)); err != nil {
			t.Errorf("удалено лишнее: %q (%v)", name, err)
		}
	}
}

// Отсутствующая папка данных — не ошибка: при первом запуске её ещё нет.
func TestCleanStaleMissingDir(t *testing.T) {
	CleanStale(filepath.Join(t.TempDir(), "нет-такой"), quietLog())
}

// Комната, созданная и брошенная, обязана закрыться сама: иначе она навсегда
// занимает место в реестре и папку на диске. Это не гипотеза — так вело себя
// каждое создание комнаты, до которого не дошёл экран.
func TestRoomClosesIfScreenNeverArrives(t *testing.T) {
	reg := NewRegistry(t.TempDir(), 0, quietLog())
	r, err := reg.Create()
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	t.Cleanup(func() { r.Close("test") })

	select {
	case <-r.Done():
		t.Fatal("комната закрылась сразу, не дождавшись экрана")
	case <-time.After(50 * time.Millisecond):
	}

	// Ждать реальную минуту в тесте незачем — двигаем дедлайн в прошлое
	// изнутри самой комнаты.
	if err := r.control(func(rr *Room) {
		rr.g.pauseDeadline = time.Now().Add(-time.Second)
	}); err != nil {
		t.Fatalf("control: %v", err)
	}
	// Разбудить цикл, чтобы он перевзвёл таймер по новому дедлайну.
	r.Submit(NewClient(), proto.Command{T: proto.CmdJoin})

	select {
	case <-r.Done():
	case <-time.After(3 * time.Second):
		t.Fatal("комната без экрана не закрылась")
	}
	if reg.Len() != 0 {
		t.Error("брошенная комната осталась в реестре")
	}
}
