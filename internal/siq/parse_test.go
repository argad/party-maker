package siq

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// packPath — фикстура из docs. В git она не лежит (61 МБ, см. .gitignore),
// поэтому тест пропускается, если файла нет.
const packPath = "../../docs/test.siq"

func openTestPack(t *testing.T) *Pack {
	t.Helper()

	if _, err := os.Stat(packPath); err != nil {
		t.Skipf("нет фикстуры %s, тест пропущен", packPath)
	}

	pack, err := Open(packPath, filepath.Join(t.TempDir(), "media"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	return pack
}

// TestOpenCounts сверяет разбор с контрольными цифрами из docs/product.md.
// Цифры даны для обычных сеток, без финального раунда.
func TestOpenCounts(t *testing.T) {
	pack := openTestPack(t)

	if got, want := len(pack.Rounds), 4; got != want {
		t.Errorf("раундов = %d, ожидалось %d (5 в паке минус финальный)", got, want)
	}
	if got, want := pack.ThemeCount(), 24; got != want {
		t.Errorf("тем = %d, ожидалось %d", got, want)
	}
	if got, want := pack.QuestionCount(), 144; got != want {
		t.Errorf("вопросов = %d, ожидалось %d", got, want)
	}
}

func TestOptionalFinal(t *testing.T) {
	p := parser{pack: &Pack{}}
	p.round(xRound{Name: "Обычный", Themes: []xTheme{{
		Name: "Тема", Questions: []xQuestion{{Atoms: []xAtom{{Text: "Вопрос"}}, Answers: []string{"Ответ"}}},
	}}})
	p.round(xRound{Type: "final", Themes: []xTheme{{Name: "Пустая"}}})
	if len(p.pack.Rounds) != 1 || p.pack.Final != nil {
		t.Fatal("пустой финал должен пропускаться")
	}
}

func TestFinalShortAnswer(t *testing.T) {
	q := Question{Answers: []string{"Фэн-шуй. Хозяин дома неравнодушен к фэн-шую."}}
	if !q.MatchesBeforeExplanation("фэн-шуй") || q.MatchesBeforeExplanation("Фэн") || q.Matches("Фэн-шуй") {
		t.Fatal("нужно точное совпадение до пояснения, только в финале")
	}
	for _, ref := range []string{"Dr. Who", "123.45", "И. С. Тургенев", "Ответ. Продолжение"} {
		q.Answers = []string{ref}
		if q.MatchesBeforeExplanation(strings.Split(ref, ".")[0]) {
			t.Errorf("ошибочно сокращён ответ %q", ref)
		}
	}
}

func TestOpenFinalRound(t *testing.T) {
	pack := openTestPack(t)
	if pack.Final == nil || pack.Final.Name != "FINAL BOSS" || len(pack.Final.Themes) != 8 {
		t.Fatal("не импортирован финал с восемью темами")
	}
	q := pack.Final.Themes[0].Questions[0]
	if !q.MatchesBeforeExplanation("тундра") || !pack.Final.Themes[1].Questions[0].MatchesBeforeExplanation("Оранжевого") {
		t.Fatal("не распознан ответ с пояснением")
	}
	if len(q.Reveal) != 1 || pack.Media[q.Reveal[0].MediaID] == nil || len(q.Answers) == 0 {
		t.Fatal("потерян ответ или иллюстрация к нему")
	}

	for _, r := range pack.Rounds {
		if r.Name == "FINAL BOSS" {
			t.Fatalf("финальный раунд %q попал в сетку", r.Name)
		}
	}
}

// TestOpenSpecialQuestions — auction и bagcat читаются и помечаются, но
// остаются обычными вопросами: у них есть цена и сценарий.
func TestOpenSpecialQuestions(t *testing.T) {
	pack := openTestPack(t)

	counts := map[Special]int{}
	forEachQuestion(pack, func(q Question) {
		counts[q.Special]++
		if q.Special != SpecialNone && len(q.Scenario) == 0 {
			t.Errorf("спецвопрос %d без сценария", q.Price)
		}
	})

	if got, want := counts[SpecialAuction], 8; got != want {
		t.Errorf("вопросов auction = %d, ожидалось %d", got, want)
	}
	if got, want := counts[SpecialBagcat], 8; got != want {
		t.Errorf("вопросов bagcat = %d, ожидалось %d", got, want)
	}
}

// TestOpenResolvesMedia — все ссылки на медиа разрешились в реальные файлы.
// Это главная проверка percent-encoding: имена в архиве закодированы,
// а ссылки в XML — нет.
func TestOpenResolvesMedia(t *testing.T) {
	pack := openTestPack(t)

	if len(pack.Warnings) > 0 {
		t.Errorf("разбор дал предупреждения, ожидалось ни одного:\n%v", pack.Warnings)
	}

	kinds := map[AtomKind]int{}
	forEachQuestion(pack, func(q Question) {
		for _, a := range append(append([]Atom{}, q.Scenario...), q.Reveal...) {
			kinds[a.Kind]++
			if a.Kind == AtomText {
				continue
			}

			m, ok := pack.Media[a.MediaID]
			if !ok {
				t.Fatalf("атом ссылается на неизвестное медиа %q", a.MediaID)
			}
			st, err := os.Stat(m.Path)
			if err != nil {
				t.Fatalf("медиа %s (%s) не распаковано: %v", m.ID, m.Name, err)
			}
			if st.Size() == 0 {
				t.Errorf("медиа %s (%s) распаковано пустым", m.ID, m.Name)
			}
		}
	})

	for kind, want := range map[AtomKind]int{AtomImage: 91, AtomVideo: 22, AtomAudio: 20} {
		if kinds[kind] != want {
			t.Errorf("атомов %s = %d, ожидалось %d", kind, kinds[kind], want)
		}
	}
}

// TestOpenSortsByPrice — сетка рисуется по возрастанию стоимости.
func TestOpenSortsByPrice(t *testing.T) {
	pack := openTestPack(t)

	for _, r := range pack.Rounds {
		for _, th := range r.Themes {
			for i := 1; i < len(th.Questions); i++ {
				if th.Questions[i-1].Price > th.Questions[i].Price {
					t.Fatalf("тема %q не отсортирована: %d перед %d",
						th.Name, th.Questions[i-1].Price, th.Questions[i].Price)
				}
			}
		}
	}
}

// TestOpenHasAnswers — ведущий судит по тексту правильного ответа, поэтому
// он должен быть у каждого вопроса, включая медийные.
func TestOpenHasAnswers(t *testing.T) {
	pack := openTestPack(t)

	forEachQuestion(pack, func(q Question) {
		if len(q.Answers) == 0 {
			t.Errorf("вопрос стоимостью %d без правильного ответа", q.Price)
		}
	})
}

func forEachQuestion(p *Pack, fn func(Question)) {
	for _, r := range p.Rounds {
		for _, th := range r.Themes {
			for _, q := range th.Questions {
				fn(q)
			}
		}
	}
}
