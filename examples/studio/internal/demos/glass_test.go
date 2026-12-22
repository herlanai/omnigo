package demos

import (
	"fmt"
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"testing"
)

func TestGlassGalleryNavigationAndOverlays(t *testing.T) {
	for _, dark := range []bool{false, true} {
		s, err := ui.NewSurface(900, 720, ui.NewTheme(dark))
		if err != nil {
			t.Fatal(err)
		}
		d := New(glassControlsID)
		mount := func() {
			t.Helper()
			if err := s.Mount(d.View()); err != nil {
				t.Fatal(err)
			}
		}
		press := func(id string) {
			t.Helper()
			if !s.Focus(id) {
				t.Fatalf("missing focus target %s", id)
			}
			if err := s.Key(ui.KeyEvent{Key: "Enter"}); err != nil {
				t.Fatal(err)
			}
			mount()
		}
		mount()
		press("pages/inputs")
		press("inputs/pin")
		if !d.glass.pinned {
			t.Fatal("schedule pin did not update")
		}
		press("pages/navigation")
		press("nav/sidebar/Favorites")
		if d.glass.location != "Favorites" {
			t.Fatal("sidebar did not select location")
		}
		press("collection/pages/next")
		press("collection/details/settings/trigger")
		if d.glass.browsePage != 2 || !d.glass.details["settings"] {
			t.Fatal("session browser failed to update")
		}
		press("nav/info")
		if _, ok := s.Bounds("nav/info-text"); !ok {
			t.Fatal("popover did not open")
		}
		if _, err := s.RenderScaled(1.25, nil); err != nil {
			t.Fatal(err)
		}
		s.Close()
		d.Close()
	}
}

func BenchmarkGlassWorkspace(b *testing.B) {
	for _, scale := range []float64{1, 2} {
		b.Run(fmt.Sprintf("%gx", scale), func(b *testing.B) {
			s, err := ui.NewSurface(1040, 840, ui.NewTheme(false))
			if err != nil {
				b.Fatal(err)
			}
			defer s.Close()
			d := New(glassControlsID)
			defer d.Close()
			if err := s.Mount(d.View()); err != nil {
				b.Fatal(err)
			}
			dst, err := s.RenderScaled(scale, nil)
			if err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			for b.Loop() {
				if err := s.RenderScaledInto(dst, scale, nil); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func TestGlassMotionPage(t *testing.T) {
	s, err := ui.NewSurface(940, 740, ui.NewTheme(true))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	d := New(glassControlsID)
	defer d.Close()
	mount := func() {
		t.Helper()
		if err := s.Mount(d.View()); err != nil {
			t.Fatal(err)
		}
	}
	press := func(id, key string) {
		t.Helper()
		if !s.Focus(id) {
			t.Fatal("missing", id)
		}
		if err := s.Key(ui.KeyEvent{Key: key}); err != nil {
			t.Fatal(err)
		}
		mount()
	}
	mount()
	press("pages/motion", "Enter")
	press("motion/reel/day", "Up")
	press("motion/slide", "End")
	press("motion/slide", "Enter")
	if d.glass.notices.Count() != 1 || !d.glass.confirmSlide.Succeeded() {
		t.Fatal("motion page did not confirm")
	}
	press("motion/group/reset", "Enter")
	if d.glass.confirmSlide.Succeeded() {
		t.Fatal("reset did not rearm")
	}
	if _, err := s.RenderScaled(1.25, nil); err != nil {
		t.Fatal(err)
	}
}
