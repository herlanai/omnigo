package marbledrop

import (
	"bytes"
	"image"
	"testing"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/plugins/game"
)

// Exercise the exported controls through actual input and frame clocks. The
// final pose, trajectory and result must survive an immediate reduced-motion run.
func TestPlayerReplay(t *testing.T) {
	for _, dark := range []bool{false, true} {
		played := playShot(t, dark, false)
		still := playShot(t, dark, true)
		if !bytes.Equal(played.Pix, still.Pix) {
			t.Fatalf("reduced motion changed the final frame, dark=%v", dark)
		}
	}
}

func playShot(t *testing.T, dark, reduced bool) *image.RGBA {
	t.Helper()
	theme := ui.NewTheme(dark)
	theme.ReduceMotion = reduced
	s, err := ui.NewSurface(760, 540, theme)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	b, err := New(Default, false)
	if err != nil {
		t.Fatal(err)
	}
	frame := func(now time.Duration) *image.RGBA {
		t.Helper()
		if err := s.Advance(now); err != nil {
			t.Fatal(err)
		}
		if err := s.Mount(b.View()); err != nil {
			t.Fatal(err)
		}
		pic, err := s.Render()
		if err != nil {
			t.Fatal(err)
		}
		return pic
	}
	press := func(id string) {
		t.Helper()
		if !s.Focus(id) {
			t.Fatal("cannot focus", id)
		}
		if err := s.Key(ui.KeyEvent{Key: "Enter"}); err != nil {
			t.Fatal(err)
		}
	}
	frame(0)
	sky := b.sky
	press("more")
	frame(0)
	press("launch")
	frame(0)
	if s.NeedsAnimation() == reduced {
		t.Fatal("unexpected animation state")
	}
	now := time.Duration(0)
	for s.NeedsAnimation() && now < 5*time.Second {
		now += time.Second / 8
		frame(now)
	}
	final := frame(now)
	if b.active == nil || b.active.done != hitGoal || s.NeedsAnimation() || b.sky != sky {
		t.Fatal("expected stationary victory frame with reused sky")
	}
	segments := 0
	b.active.trail.Segments(func(start, end game.Point, _ float64) {
		if start == end {
			t.Fatal("duplicate sample")
		}
		segments++
	})
	if segments == 0 {
		t.Fatal("missing trail")
	}
	press("reset")
	frame(now)
	if b.active != nil || s.NeedsAnimation() {
		t.Fatal("reset retained shot")
	}
	return final
}
