package room

import (
	"context"
	"maps"
	"sync/atomic"

	"github.com/argad/party-maker/internal/proto"
	"github.com/argad/party-maker/internal/siq"
	"github.com/argad/party-maker/internal/tts"
)

type narrationJob struct {
	engine    *tts.Engine
	pack      *siq.Pack
	voice     string
	updates   chan tts.Update
	cancel    context.CancelFunc
	published atomic.Pointer[tts.Clip]
}

func (g *game) resetNarration(voice string, speed int) {
	g.narration = &proto.Narration{Voice: voice, Speed: speed, Total: -1}
	g.clips = make(map[string]tts.Clip)
}

func (g *game) cmdNarration(p *participant, c proto.Command) *proto.Error {
	if p.role != proto.RoleScreen || g.narration == nil {
		return errf(proto.ErrForbidden, "озвучка недоступна")
	}
	if g.phase != proto.PhaseLobby {
		return errf(proto.ErrWrongPhase, "озвучку меняют в лобби")
	}
	if c.Voice != "" && !tts.ValidVoice(c.Voice) || c.Speed < 80 || c.Speed > 140 {
		return errf(proto.ErrBadRequest, "неизвестный голос или скорость")
	}
	if c.Voice != g.narration.Voice {
		g.resetNarration(c.Voice, c.Speed)
	} else {
		g.narration.Speed = c.Speed
	}
	return nil
}

func (g *game) speechURL(c tts.Clip) string {
	return "/media/" + g.code + "/speech/" + c.ID
}

func (r *Room) syncNarration() {
	j, g := &r.speech, r.g
	if j.engine == nil {
		return
	}
	voice := g.narration.Voice
	if g.closed || g.phase == proto.PhaseGameOver || g.final != nil {
		voice = ""
	}
	if j.pack != g.pack || j.voice != voice {
		if j.cancel != nil {
			j.cancel()
		}
		j.pack, j.voice, j.updates = g.pack, voice, nil
		if voice != "" && g.pack != nil {
			ctx, cancel := context.WithCancel(context.Background())
			j.cancel = cancel
			j.updates = make(chan tts.Update)
			go j.engine.Prepare(ctx, g.pack, voice, j.updates)
		}
	}
	// HTTP видит только опубликованный пример или текущий вопрос.
	var clip tts.Clip
	if g.phase == proto.PhaseLobby {
		clip = g.clips[tts.Preview]
	} else if g.cur != nil {
		clip = g.cur.speech
	}
	j.published.Store(&clip)
}

func (g *game) applyNarration(u tts.Update) {
	maps.Copy(g.clips, u.Clips)
	n := g.narration
	n.Total, n.Ready, n.Failed = u.Total, u.Ready, u.Failed
	if c, ok := g.clips[tts.Preview]; ok {
		n.Preview = g.speechURL(c)
	}
}

func (r *Room) SpeechPath(id string) string {
	if c := r.speech.published.Load(); c != nil && c.ID == id {
		return c.Path
	}
	return ""
}
