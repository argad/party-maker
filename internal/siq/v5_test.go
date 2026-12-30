package siq

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Формат SIQ версии 5 отличается от четвёртой почти всем, кроме архива:
// содержимое лежит в <params> вместо <scenario>, медиа помечено isRef,
// спецвопросы называются secret и stake, а у вопросов с вариантами ответа
// в <right><answer> стоит буква.
//
// Пак собирается прямо здесь, чтобы проверка не зависела от больших файлов
// в docs/, которых в git нет.

const v5Content = `<?xml version="1.0" encoding="utf-8"?>` +
	`<package name="Пятая версия" version="5" xmlns="https://github.com/VladimirKhil/SI/blob/master/assets/siq_5.xsd">` +
	`<rounds>` +
	`<round name="Раунд"><themes><theme name="Тема"><questions>` +

	// Обычный текстовый вопрос с картинкой в раскрытии.
	`<question price="100"><params>` +
	`<param name="question" type="content"><item>Столица Франции?</item></param>` +
	`<param name="answer" type="content"><item type="image" isRef="True">ответ.png</item></param>` +
	`</params><right><answer>Париж</answer></right></question>` +

	// Медиавопрос: ссылка на файл архива.
	`<question price="200"><params>` +
	`<param name="question" type="content"><item type="audio" isRef="True" placement="background">трек.mp3</item></param>` +
	`</params><right><answer>Ответ</answer></right></question>` +

	// Вопрос с вариантами: правильный ответ — буква.
	`<question price="300"><params>` +
	`<param name="question" type="content"><item>Когда появился первый сенсорный телефон?</item></param>` +
	`<param name="answerType">select</param>` +
	`<param name="answerOptions" type="group">` +
	`<param name="A" type="content"><item>2003</item></param>` +
	`<param name="B" type="content"><item>2007</item></param>` +
	`</param>` +
	`</params><right><answer>B</answer></right></question>` +

	// Спецвопросы под именами пятой версии.
	`<question price="400" type="secret"><params>` +
	`<param name="question" type="content"><item>Кот в мешке</item></param>` +
	`</params><right><answer>Ответ</answer></right></question>` +
	`<question price="500" type="stake"><params>` +
	`<param name="question" type="content"><item>Аукцион</item></param>` +
	`</params><right><answer>Ответ</answer></right></question>` +

	// Медиа не из архива: играть нечем, вопрос должен отвалиться.
	`<question price="600"><params>` +
	`<param name="question" type="content"><item type="image">https://example.com/a.png</item></param>` +
	`</params><right><answer>Ответ</answer></right></question>` +

	`</questions></theme></themes></round>` +
	`<round name="Финал" type="final"><themes><theme name="Финальная"><questions>` +
	`<question price="0"><params><param name="question" type="content"><item>Финал</item></param></params>` +
	`<right><answer>Ответ</answer></right></question>` +
	`</questions></theme></themes></round>` +
	`</rounds></package>`

func writeV5Pack(t *testing.T) string {
	t.Helper()

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	add := func(name string, body []byte) {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("создать %s: %v", name, err)
		}
		if _, err := w.Write(body); err != nil {
			t.Fatalf("записать %s: %v", name, err)
		}
	}

	// BOM на месте: настоящие паки его содержат, и парсер обязан его снимать.
	add("content.xml", append([]byte{0xEF, 0xBB, 0xBF}, []byte(v5Content)...))
	// Имена в архиве percent-encoded, а ссылки в XML — нет.
	add("Images/%D0%BE%D1%82%D0%B2%D0%B5%D1%82.png", []byte("png"))
	add("Audio/%D1%82%D1%80%D0%B5%D0%BA.mp3", []byte("mp3"))

	if err := zw.Close(); err != nil {
		t.Fatalf("закрыть архив: %v", err)
	}

	path := filepath.Join(t.TempDir(), "v5.siq")
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatalf("сохранить пак: %v", err)
	}
	return path
}

func openV5(t *testing.T) *Pack {
	t.Helper()
	pack, err := Open(writeV5Pack(t), filepath.Join(t.TempDir(), "media"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	return pack
}

func TestV5Structure(t *testing.T) {
	pack := openV5(t)

	if got, want := len(pack.Rounds), 1; got != want {
		t.Errorf("обычных раундов = %d, ожидался %d", got, want)
	}
	if pack.Final == nil || len(pack.Final.Themes) != 1 || pack.Final.Themes[0].Questions[0].Scenario[0].Text != "Финал" {
		t.Fatal("не прочитан финал с одной темой")
	}
	// Шесть вопросов минус один со ссылкой на внешний адрес.
	if got, want := pack.QuestionCount(), 5; got != want {
		t.Errorf("вопросов = %d, ожидалось %d", got, want)
	}
	// Внешняя ссылка даёт два предупреждения: пропущено медиа, а следом
	// и сам вопрос — играть в нём стало нечего.
	if len(pack.Warnings) != 2 {
		t.Errorf("предупреждений = %d, ожидалось два: %v", len(pack.Warnings), pack.Warnings)
	}
}

// В пятой версии вопрос и ответ разделены параметрами, marker не нужен.
func TestV5SplitsQuestionAndAnswer(t *testing.T) {
	q := questionAt(t, openV5(t), 100)

	if len(q.Scenario) != 1 || q.Scenario[0].Kind != AtomText {
		t.Fatalf("сценарий = %+v, ожидался один текстовый атом", q.Scenario)
	}
	if len(q.Reveal) != 1 || q.Reveal[0].Kind != AtomImage {
		t.Fatalf("раскрытие = %+v, ожидалась одна картинка", q.Reveal)
	}
}

func TestV5ResolvesRefMedia(t *testing.T) {
	pack := openV5(t)
	q := questionAt(t, pack, 200)

	if len(q.Scenario) != 1 || q.Scenario[0].Kind != AtomAudio {
		t.Fatalf("сценарий = %+v, ожидался звук", q.Scenario)
	}
	m, ok := pack.Media[q.Scenario[0].MediaID]
	if !ok {
		t.Fatal("звук не попал в индекс медиа")
	}
	if _, err := os.Stat(m.Path); err != nil {
		t.Fatalf("звук не распакован: %v", err)
	}
}

// Варианты ответа обязаны попасть на экран: без них отвечать не на что,
// ведь правильный ответ — это буква.
func TestV5AnswerOptions(t *testing.T) {
	q := questionAt(t, openV5(t), 300)

	var text string
	for _, a := range q.Scenario {
		text += a.Text + "\n"
	}
	for _, want := range []string{"A: 2003", "B: 2007"} {
		if !strings.Contains(text, want) {
			t.Errorf("в сценарии нет варианта %q:\n%s", want, text)
		}
	}

	// Человек скорее напишет «2007», чем «B», — принимаем оба.
	if !q.Matches("B") {
		t.Error("буква варианта не засчитывается")
	}
	if !q.Matches("2007") {
		t.Errorf("текст правильного варианта не засчитывается, ответы = %q", q.Answers)
	}
	if q.Matches("2003") {
		t.Error("засчитан неверный вариант")
	}
}

// secret и stake — это те же кот в мешке и аукцион, только по-новому названные.
func TestV5SpecialTypes(t *testing.T) {
	pack := openV5(t)

	if got := questionAt(t, pack, 400).Special; got != SpecialBagcat {
		t.Errorf("secret распознан как %q, ожидался %q", got, SpecialBagcat)
	}
	if got := questionAt(t, pack, 500).Special; got != SpecialAuction {
		t.Errorf("stake распознан как %q, ожидался %q", got, SpecialAuction)
	}
}

func questionAt(t *testing.T, p *Pack, price int) Question {
	t.Helper()
	for _, r := range p.Rounds {
		for _, th := range r.Themes {
			for _, q := range th.Questions {
				if q.Price == price {
					return q
				}
			}
		}
	}
	t.Fatalf("в паке нет вопроса за %d", price)
	return Question{}
}
