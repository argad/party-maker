package tts

import (
	"context"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/argad/party-maker/internal/siq"
)

const Preview = "Добрый вечер! Внимание, вопрос. Какая планета находится ближе всего к Солнцу?"

type Clip struct {
	ID, Path string
	Duration time.Duration
}

// worker.py пишет моно PCM16, 24 кГц. Для аварийного таймера
// достаточно верхней оценки с учётом заголовка.
func (c *Clip) measure() bool {
	info, err := os.Stat(c.Path)
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 44 {
		return false
	}
	c.Duration = time.Duration(info.Size()) * time.Second / 48000
	return true
}

func ValidVoice(voice string) bool {
	switch voice {
	case "Ryan", "Aiden", "Vivian", "Serena":
		return true
	}
	return false
}

// Text использует только видимую часть вопроса, включая варианты ответа.
// Существующее аудио или видео всегда приоритетнее голоса.
func Text(q siq.Question) string {
	var parts []string
	for _, a := range q.Scenario {
		switch a.Kind {
		case siq.AtomAudio, siq.AtomVideo:
			return ""
		case siq.AtomText:
			parts = append(parts, strings.TrimSpace(a.Text))
		}
	}
	return strings.TrimSpace(strings.Join(parts, "\n"))
}

type Update struct {
	Total, Ready, Failed int
	Clips                map[string]Clip
}

// Prepare сначала отдаёт все попадания кеша одним сообщением, затем
// синтезирует недостающее по порядку раундов. Карты после отправки неизменны.
func (e *Engine) Prepare(ctx context.Context, p *siq.Pack, voice string, updates chan<- Update) {
	var order []string
	counts := make(map[string]int)
	u := Update{Clips: make(map[string]Clip)}
	for _, r := range p.Rounds {
		for _, theme := range r.Themes {
			for _, q := range theme.Questions {
				text := Text(q)
				if text == "" {
					continue
				}
				u.Total++
				if utf8.RuneCountInString(text) > 1200 {
					u.Failed++
					continue
				}
				if counts[text] == 0 && text != Preview {
					order = append(order, text)
				}
				counts[text]++
			}
		}
	}
	send := func() bool {
		select {
		case updates <- u:
			return true
		case <-ctx.Done():
			return false
		}
	}
	var missing []string
	if u.Total > u.Failed {
		for _, text := range append([]string{Preview}, order...) {
			if ctx.Err() != nil {
				return
			}
			c := e.clip(voice, text)
			if c.measure() {
				u.Clips[text] = c
				u.Ready += counts[text]
			} else {
				missing = append(missing, text)
			}
		}
	}
	if !send() {
		return
	}
	failures := 0
	for _, text := range missing {
		c := e.clip(voice, text)
		u.Clips = nil
		if err := e.synthesize(ctx, voice, text, c); err != nil || !c.measure() {
			if ctx.Err() != nil {
				return
			}
			e.log.Warn("не удалось озвучить вопрос", "voice", voice, "err", err)
			u.Failed += counts[text]
			failures++
			if failures >= 3 {
				u.Failed = u.Total - u.Ready
				send()
				return
			}
		} else {
			failures = 0
			u.Clips = map[string]Clip{text: c}
			u.Ready += counts[text]
		}
		if !send() {
			return
		}
	}
}
