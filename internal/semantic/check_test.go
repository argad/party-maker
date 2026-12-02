package semantic

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/argad/party-maker/internal/siq"
)

// Integration check against an installed model. Normal CI needs no Ollama.
func TestLocalModel(t *testing.T) {
	model := os.Getenv("PM_TEST_AI_MODEL")
	if model == "" {
		t.Skip("set PM_TEST_AI_MODEL to run local inference")
	}
	const track = "Pharaoh, Boulevard Depo- 5 минут назад"
	for _, tc := range []struct {
		question, reference, answer string
		want                        bool
	}{
		{"Как называется врач, который лечит глаза?", "офтальмолог", "окулист", true},
		{"", "уоллес и громит: проклятие кролика-оборотня", "Побег из курятника", false},
		{"", "уоллес и громит: проклятие кролика-оборотня", "Wallace & Gromit: The Curse of the Were-Rabbit", true},
		{"", track, "5 минут назад", true},
		{"", track, "Boulevard Depo", true},
		{"", track, "Pharaoh и Boulevard Depo — 5 минут назад", true},
		{"", track, "Pharaoh — 10 минут назад", false},
		{"Какой царь основал Санкт-Петербург?", "Пётр I", "Пётр II", false},
	} {
		t.Run(tc.answer, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			q := siq.Question{Answers: []string{tc.reference}, Scenario: []siq.Atom{{Kind: siq.AtomText, Text: tc.question}}}
			if tc.reference == track {
				q.Scenario = []siq.Atom{{Kind: siq.AtomAudio}}
			}
			got, err := Check(ctx, model, q, tc.answer)
			if err != nil || got != tc.want {
				t.Fatalf("accepted=%v, err=%v", got, err)
			}
		})
	}
}
