// Package siq читает паки вопросов в формате SIGame (.siq).
//
// Поддерживаются обе версии формата, четвёртая и пятая: они отличаются
// разметкой содержимого вопроса, см. parse.go.
//
// Формат разобран в docs/product.md. Кратко: zip-архив, внутри content.xml
// со структурой пака и папки Images/, Video/, Audio/ с медиа. Имена файлов
// в архиве percent-encoded, а ссылки в XML — нет.
package siq

import "strings"

// AtomKind — вид содержимого атома сценария.
type AtomKind string

const (
	AtomText  AtomKind = "text"
	AtomImage AtomKind = "image"
	AtomVideo AtomKind = "video"
	AtomAudio AtomKind = "audio"
)

// Special — особый тип вопроса из пака.
//
// В MVP такие вопросы играются как обычные: тип читается, но на ход игры
// не влияет. Хранится, чтобы позже включить механики без переразбора паков.
type Special string

const (
	SpecialNone    Special = ""
	SpecialAuction Special = "auction"
	SpecialBagcat  Special = "bagcat"
)

// Pack — разобранный пак вопросов.
type Pack struct {
	Name   string
	Rounds []Round

	// Media — все медиафайлы, на которые ссылается пак, по ID.
	// Файлы уже распакованы в MediaDir под именами вида "m12.jpg".
	Media    map[string]*Media
	MediaDir string

	// Warnings — что было отброшено при разборе: битые ссылки на медиа,
	// пустые вопросы и темы. Не ошибка, но повод показать ведущему.
	Warnings []string
}

type Round struct {
	Name   string
	Themes []Theme
}

type Theme struct {
	Name    string
	Comment string
	// Questions отсортированы по возрастанию стоимости — так же, как рисуется
	// сетка. Порядок в файле не гарантирован.
	Questions []Question
}

type Question struct {
	Price   int
	Special Special

	// Scenario — что показывать при вопросе (атомы до marker).
	Scenario []Atom
	// Reveal — что показывать при раскрытии ответа (атомы после marker).
	Reveal []Atom
	// Answers — правильные ответы из <right>. Всегда текст, поэтому доступны
	// ведущему на телефоне даже для медийного вопроса.
	Answers []string
}

// Matches — засчитывается ли введённый ответ.
//
// Точное совпадение без учёта регистра с любым из правильных ответов.
// Пробелы по краям не в счёт: их приносит и разбор пака, и экранная
// клавиатура телефона, к самому ответу они отношения не имеют.
//
// Живёт здесь, а не в игровой логике, потому что список принимаемых ответов
// формирует именно разбор пака: у вопросов с вариантами к букве добавляется
// текст правильного варианта.
func (q Question) Matches(text string) bool {
	got := strings.TrimSpace(text)
	if got == "" {
		return false
	}
	for _, want := range q.Answers {
		if strings.EqualFold(strings.TrimSpace(want), got) {
			return true
		}
	}
	return false
}

// Atom — единица содержимого вопроса: либо текст, либо ссылка на медиа.
type Atom struct {
	Kind AtomKind
	// Text заполнен для Kind == AtomText.
	Text string
	// MediaID заполнен для остальных видов, ключ в Pack.Media.
	MediaID string
}

// Media — распакованный медиафайл.
type Media struct {
	ID   string
	Kind AtomKind
	// Name — исходное имя из пака, для логов и отладки.
	Name string
	// Path — файл на диске. Имя строит парсер, из запроса оно не приходит,
	// поэтому path traversal тут невозможен by design.
	Path        string
	ContentType string
	Size        int64
}

// QuestionCount возвращает число вопросов в паке. Для тестов и для показа
// ведущему при импорте.
func (p *Pack) QuestionCount() int {
	n := 0
	for _, r := range p.Rounds {
		for _, t := range r.Themes {
			n += len(t.Questions)
		}
	}
	return n
}

// ThemeCount возвращает число тем в паке.
func (p *Pack) ThemeCount() int {
	n := 0
	for _, r := range p.Rounds {
		n += len(r.Themes)
	}
	return n
}
