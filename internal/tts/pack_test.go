package tts

import (
	"context"
	"log/slog"
	"os"
	"strings"
	"testing"

	"github.com/argad/party-maker/internal/siq"
)

func TestSpeechSource(t *testing.T) {
	q := siq.Question{
		Scenario: []siq.Atom{{Kind: siq.AtomImage}, {Kind: siq.AtomText, Text: " Вопрос? "}, {Kind: siq.AtomText, Text: "А. Да\nБ. Нет"}},
		Reveal:   []siq.Atom{{Kind: siq.AtomText, Text: "Решение"}}, Answers: []string{"Ответ"},
	}
	if text := Text(q); text != "Вопрос?\nА. Да\nБ. Нет" {
		t.Fatal(text)
	}
	for _, kind := range []siq.AtomKind{siq.AtomVideo, siq.AtomAudio} {
		mixed := q
		mixed.Scenario = append(mixed.Scenario, siq.Atom{Kind: kind})
		if Text(mixed) != "" {
			t.Fatal("mixed question should keep its own audio")
		}
	}
}

func TestCacheReuseAndFailures(t *testing.T) {
	dir := t.TempDir()
	e, err := New(dir, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	for _, text := range []string{Preview, "Вопрос"} {
		c := e.clip("Ryan", text)
		if e.clip("Serena", text).ID == c.ID {
			t.Fatal("voice missing in key")
		}
		if err := os.WriteFile(c.Path, make([]byte, 48044), 0600); err != nil {
			t.Fatal(err)
		}
	}
	var questions []siq.Question
	for _, text := range []string{"Вопрос", "Вопрос", "", strings.Repeat("а", 1201), "Нет в кеше"} {
		questions = append(questions, siq.Question{Scenario: []siq.Atom{{Kind: siq.AtomText, Text: text}}})
	}
	p := &siq.Pack{Rounds: []siq.Round{{Themes: []siq.Theme{{Questions: questions}}}}}
	other, err := New(dir, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	updates := make(chan Update, 8)
	other.Prepare(context.Background(), p, "Ryan", updates)
	if len(updates) != 2 {
		t.Fatalf("updates %d", len(updates))
	}
	first := <-updates
	if first.Total != 4 || first.Ready != 2 || first.Failed != 1 || len(first.Clips) != 2 || first.Clips["Вопрос"].Duration <= 0 {
		t.Fatal(first)
	}
	// В тестовом каталоге нет Python. Остальные вопросы сохраняют озвучку.
	if last := <-updates; last.Ready != 2 || last.Failed != 2 {
		t.Fatal(last)
	}
}
