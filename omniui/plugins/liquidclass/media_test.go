package liquidclass

import (
	"testing"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

func TestAudioTransportClockAndSuspension(t *testing.T) {
	s := dataSurface(t, false)
	updates := 0
	state := &MediaState{Duration: 20 * time.Second, OnChange: func() { updates++ }}
	build := func() *ui.Element {
		return AudioPlayer("audio", state, AudioOptions{Waveform: []float64{0, .8, 1, .2}})
	}
	mountData(t, s, build())
	dataPress(t, s, "audio/play")
	advance := func(seconds int) {
		t.Helper()
		if err := s.Advance(time.Duration(seconds) * time.Second); err != nil {
			t.Fatal(err)
		}
	}
	advance(0)
	advance(3)
	if state.Position != 3*time.Second || updates != 1 {
		t.Fatal(state, updates)
	}
	dataKey(t, s, "audio/seek", "Right")
	dataPress(t, s, "audio/forward")
	if state.Position != 18*time.Second {
		t.Fatal(state.Position)
	}
	dataPress(t, s, "audio/loop")
	advance(8)
	if state.Position != 3*time.Second || !state.Playing {
		t.Fatal("repeat", state)
	}
	s.SetActive(false)
	advance(15)
	s.SetActive(true)
	advance(16)
	if state.Position != 3*time.Second {
		t.Fatal("inactive time included", state)
	}
	dataPress(t, s, "audio/rate")
	mountData(t, s, build())
	dataPress(t, s, "audio/speeds/item/2×")
	mountData(t, s, build())
	advance(17)
	if state.Position != 5*time.Second || state.Rate != 2 {
		t.Fatal("speed change", state)
	}
	dataPress(t, s, "audio/mute")
	mountData(t, s, build())
	if state.Muted || state.Volume != 1 {
		t.Fatal("zero volume mute toggle", state)
	}
	dataKey(t, s, "audio/volume", "Down")
	if state.Volume != .99 {
		t.Fatal("volume", state.Volume)
	}
	dataPress(t, s, "audio/loop")
	advance(30)
	if state.Position != state.Duration || state.Playing {
		t.Fatal("didn't stop", state)
	}
	if _, scheduled := s.NextWakeup(); scheduled {
		t.Fatal("ended playback still scheduled frames")
	}
	dataPress(t, s, "audio/play")
	if state.Position != 0 || !state.Playing {
		t.Fatal("replay", state)
	}
	advance(31)
	mountData(t, s, ui.Text("gone", "gone"))
	advance(50)
	mountData(t, s, build())
	advance(51)
	if state.Position != 0 {
		t.Fatal("unmounted time included", state)
	}
	if _, err := s.Render(); err != nil {
		t.Fatal(err)
	}
}

func TestVideoCallbacksExternalClockAndProtectedTransport(t *testing.T) {
	s := dataSurface(t, true)
	state := &MediaState{Duration: time.Minute, Position: 10 * time.Second, ExternalClock: true}
	fullscreen := false
	var frame, caption time.Duration
	build := func() *ui.Element {
		return VideoPlayer("video", state, VideoOptions{
			Title: "Sunset", OnFullscreen: func() { fullscreen = true },
			DrawFrame: func(p *ui.Painter, r ui.Rect, at time.Duration) { frame = at; p.Fill(r, p.Theme().Muted, 12) },
			CaptionAt: func(at time.Duration) string { caption = at; return "Dusk" },
		})
	}
	mountData(t, s, build())
	dataPress(t, s, "video/picture")
	dataPress(t, s, "video/fullscreen")
	dataPress(t, s, "video/cc")
	if err := s.Advance(40 * time.Second); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Render(); err != nil {
		t.Fatal(err)
	}
	if !fullscreen || !state.Playing || frame != 10*time.Second || caption != frame || state.Position != frame {
		t.Fatal("callbacks/clock", state, frame, caption)
	}
	for _, e := range []*ui.Element{build().ReadOnly(true), build().Disabled(true)} {
		mountData(t, s, e)
		if err := s.AccessibilityAction("video/play", "press", ""); err == nil {
			t.Fatal("protected play")
		}
		if err := s.AccessibilityAction("video/seek", "increment", ""); err == nil {
			t.Fatal("protected seek")
		}
	}
}

func TestVideoInsetTransport(t *testing.T) {
	for _, dark := range []bool{false, true} {
		s := dataSurface(t, dark)
		state := MediaState{Duration: 28 * time.Second, Volume: 1}
		mountData(t, s, VideoPlayer("view", &state, VideoOptions{Height: 182, Title: "Video", CaptionAt: func(time.Duration) string { return "Hello" }, OnFullscreen: func() {}}).Width(323))
		outer, _ := s.Bounds("view")
		picture, _ := s.Bounds("view/picture")
		bar, _ := s.Bounds("view/bar")
		if picture != outer || bar.X <= picture.X || bar.Y+bar.H >= picture.Y+picture.H {
			t.Fatal("uncontained video", picture, outer, bar)
		}
		for _, control := range []string{"play", "mute", "seek", "volume", "cc", "rate", "fullscreen"} {
			id := "view/" + control
			r, ok := s.VisibleBounds(id)
			if !ok || r.W <= 0 || s.HitTest(r.X+r.W/2, r.Y+r.H/2) != id {
				t.Fatalf("unreachable %s at %v", id, r)
			}
		}
		dataKey(t, s, "view/seek", "Right")
		if state.Position != 5*time.Second {
			t.Fatal("seek", state.Position)
		}
		if _, err := s.RenderScaled(1.25, nil); err != nil {
			t.Fatal(err)
		}
	}
}
