package siq

import "testing"

func TestMusicTitleAfterUnspacedHyphen(t *testing.T) {
	q := Question{Scenario: []Atom{{Kind: AtomAudio}}, Answers: []string{"Pharaoh, Boulevard Depo- 5 минут назад"}}
	if q.ExactCredit("5 минут назад", true) != HalfCredit {
		t.Fatal("rejected exact track title after hyphen")
	}
}

func TestMusicAnswer(t *testing.T) {
	q := Question{Scenario: []Atom{{Kind: AtomAudio}}, Answers: []string{"Ленинград - Экспонат"}}
	for _, answer := range []string{"Экспонат", " ленинград ", "Ленинград - Экспонат"} {
		if q.ExactCredit(answer, true) == NoCredit {
			t.Errorf("rejected %q", answer)
		}
	}
	for _, answer := range []string{"Другая группа - Экспонат", "Ленинград - Другая песня", "Экспо"} {
		if q.ExactCredit(answer, true) != NoCredit {
			t.Errorf("accepted %q", answer)
		}
	}
	if q.ExactCredit("Экспонат", false) != NoCredit {
		t.Fatal("half credit is disabled")
	}
	q.Answers = append(q.Answers, "Ленинград")
	if q.ExactCredit("Ленинград", true) != FullCredit {
		t.Fatal("full alternative must win over a partial match")
	}
	q.Scenario = append(q.Scenario, Atom{Kind: AtomText, Text: "Назовите исполнителя"})
	if q.ExactCredit("Экспонат", true) != NoCredit {
		t.Error("accepted track title for question with explicit instructions")
	}
}
