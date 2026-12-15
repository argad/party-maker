// Package siq читает паки вопросов в формате SIGame (.siq).
//
// Поддерживаются обе версии формата, четвёртая и пятая: они отличаются
// разметкой содержимого вопроса, см. parse.go.
//
// Формат разобран в docs/product.md. Кратко: zip-архив, внутри content.xml
// со структурой пака и папки Images/, Video/, Audio/ с медиа. Имена файлов
// в архиве percent-encoded, а ссылки в XML — нет.
package siq

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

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
	Final  *Round // Отдельно от сеток и их статистики. nil, если финала нет.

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

type Credit int

const (
	NoCredit Credit = iota
	HalfCredit
	FullCredit
)

// Matches проверяет полный ответ по всем допустимым вариантам.
func (q Question) Matches(text string) bool {
	got := strings.TrimSpace(text)
	for _, ref := range q.Answers {
		if got != "" && strings.EqualFold(got, strings.TrimSpace(ref)) {
			return true
		}
	}
	return false
}

// MatchesBeforeExplanation учитывает запись «Тундра. Саб-Зиро владеет…»
// из финала test.siq. В некоторых темах пробел после точки отсутствует.
// Не отрезаем инициалы, десятичные дроби и части названий вроде «Dr. Who».
func (q Question) MatchesBeforeExplanation(text string) bool {
	for _, ref := range q.Answers {
		short, rest, ok := strings.Cut(ref, ".")
		if !ok || utf8.RuneCountInString(short) < 3 || !strings.EqualFold(text, short) {
			continue
		}
		rest = strings.TrimSpace(rest)
		first, _ := utf8.DecodeRuneInString(rest)
		if unicode.IsUpper(first) && len(strings.Fields(rest)) >= 4 {
			return true
		}
	}
	return false
}

type MusicPair struct {
	Artist string `json:"artist"`
	Title  string `json:"title"`
}

// MusicPairs распознаёт пары в аудиовопросах без дополнительных указаний.
func (q Question) MusicPairs() []MusicPair {
	if len(q.Scenario) != 1 || q.Scenario[0].Kind != AtomAudio {
		return nil
	}
	var pairs []MusicPair
	for _, ref := range q.Answers {
		for _, sep := range []string{" - ", " – ", " — ", "- ", " -", "—", "–", "-"} {
			if sep == "-" && strings.Count(ref, sep) != 1 {
				continue
			}
			a, t, ok := strings.Cut(ref, sep)
			a, t = strings.TrimSpace(a), strings.TrimSpace(t)
			if ok && a != "" && t != "" {
				pairs = append(pairs, MusicPair{a, t})
				break
			}
		}
	}
	return pairs
}

func (q Question) ExactCredit(answer string, allowHalf bool) Credit {
	if q.Matches(answer) {
		return FullCredit
	}
	if allowHalf {
		got := strings.TrimSpace(answer)
		for _, pair := range q.MusicPairs() {
			if strings.EqualFold(got, pair.Artist) || strings.EqualFold(got, pair.Title) {
				return HalfCredit
			}
		}
	}
	return NoCredit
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
