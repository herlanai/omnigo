package main

import (
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"testing"
	"time"
)

func TestGalleryPages(t *testing.T) {
	for _, dark := range []bool{false, true} {
		g := newGallery(dark)
		s, err := ui.NewSurface(740, 460, g.theme())
		if err != nil {
			t.Fatal(err)
		}
		check := func(err error) {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
		}
		mount := func() { t.Helper(); check(s.Mount(g.view())) }
		mount()
		for _, id := range []string{"duration/45", "date/minute", "save", "review", "confirm", "preset/group/full"} {
			r, ok := s.Bounds(id)
			if !ok || r.W < 30 || r.X+r.W > 740 || r.X < 0 {
				t.Fatalf("invalid %s bounds %+v", id, r)
			}
		}
		check(s.ScrollTo("workspace", 0, 250))
		if r, ok := s.VisibleBounds("confirm"); !ok || r.H < 40 {
			t.Fatalf("cannot reach slide action %+v", r)
		}
		frame, err := s.Render()
		check(err)
		if !s.Focus("pages/library") {
			t.Fatal("library not focusable")
		}
		check(s.Key(ui.KeyEvent{Key: "Enter"}))
		if !g.turnPage || g.page != "library" {
			t.Fatal("page not switched")
		}
		g.wave.Start(frame)
		mount()
		for _, n := range []time.Duration{0, 250, 700} {
			check(s.Advance(n * time.Millisecond))
			_, err := s.RenderScaled(1.25, nil)
			check(err)
		}
		if g.wave.Running() || s.NeedsAnimation() {
			t.Fatal("idle gallery still animating")
		}
		if !s.Focus("search/query/input") {
			t.Fatal("search missing")
		}
		check(s.TextInput("rain"))
		mount()
		check(s.Key(ui.KeyEvent{Key: "Enter"}))
		mount()
		if g.preset.Value != "rain" || g.toast.Count() != 1 {
			t.Fatal("search did not apply sound")
		}
		check(s.Close())
	}
}
