package room

import (
	"testing"
	"time"

	"github.com/argad/party-maker/internal/proto"
	"github.com/argad/party-maker/internal/tts"
)

func TestNarrationPlayback(t *testing.T) {
	for _, end := range []string{"ended", "failed", "timeout", "late"} {
		t.Run(end, func(t *testing.T) {
			f := newFixture(t, 1, true)
			cmd := proto.Command{T: proto.CmdNarration, Voice: "Ryan", Speed: 100}
			f.refuse(f.screen, cmd)
			f.g.resetNarration("", 100)
			f.refuse(f.host, cmd)
			f.refuse(f.players[0], cmd)
			f.refuse(f.screen, proto.Command{T: proto.CmdNarration, Voice: "invalid", Speed: 100})
			f.do(f.screen, cmd)
			update := tts.Update{Ready: 1, Total: 4, Clips: map[string]tts.Clip{"a1": {ID: "first.wav", Duration: 12 * time.Second}}}
			if end != "late" {
				f.g.applyNarration(update)
			}
			f.start()
			f.refuse(f.screen, cmd)
			f.do(f.screen, proto.Command{T: proto.CmdPick})
			if end == "late" {
				f.g.applyNarration(update)
				if f.g.cur.playbackID != 0 || f.g.remainingMS(f.now) != f.g.settings.ReadMS {
					t.Fatal("late speech changed current question")
				}
				f.expire()
				f.wantPhase(proto.PhaseBuzzOpen)
				return
			}
			st := projected(t, f, proto.RoleScreen)
			if st.Current.Speech == "" || st.Current.PlaybackID == 0 || st.RemainingMS != 0 {
				t.Fatal(st)
			}
			for _, role := range []proto.Role{proto.RoleHost, proto.RolePlayer} {
				other := projected(t, f, role)
				if other.Narration != nil || other.Current.Speech != "" || other.Current.PlaybackID != 0 {
					t.Fatal("speech exposed to phone")
				}
			}
			done := proto.Command{T: proto.CmdMediaDone, PlaybackID: st.Current.PlaybackID, Failed: end == "failed"}
			f.refuse(f.players[0], done)
			f.advance(7 * time.Second)
			f.wantPhase(proto.PhaseQuestionShown)
			if end == "timeout" {
				f.expire()
			} else {
				f.do(f.screen, done)
			}
			if end == "failed" {
				if f.g.remainingMS(f.now) != f.g.settings.ReadMS {
					t.Fatal("missing fallback timer")
				}
				f.expire()
			}
			f.wantPhase(proto.PhaseBuzzOpen)
			if f.g.remainingMS(f.now) != f.g.settings.BuzzMS || f.g.cur.speech.ID != "" {
				t.Fatal("incorrect state after narration")
			}
			f.refuse(f.screen, done)
		})
	}
}

func TestNarrationChange(t *testing.T) {
	f := newFixture(t, 1, false)
	f.g.resetNarration("Ryan", 100)
	f.g.applyNarration(tts.Update{Ready: 1, Total: 4, Clips: map[string]tts.Clip{"a1": {ID: "a.wav"}}})
	f.do(f.screen, proto.Command{T: proto.CmdNarration, Voice: "Ryan", Speed: 120})
	if len(f.g.clips) != 1 {
		t.Fatal("speed should not invalidate the cache")
	}
	f.do(f.screen, proto.Command{T: proto.CmdNarration, Voice: "Vivian", Speed: 120})
	if len(f.g.clips) != 0 {
		t.Fatal("voice should invalidate the old clips")
	}
}
