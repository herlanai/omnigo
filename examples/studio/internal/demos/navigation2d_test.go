package demos

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniwindow/host"
)

func TestNavigationInput(t *testing.T) {
	for _, dark := range []bool{false, true} {
		w, err := Window("game-control/navigation", dark, host.WindowServices{})
		if err != nil {
			t.Fatal(err)
		}
		defer w.Close()
		width, height := w.Width, w.Height
		if !dark {
			width, height = w.MinWidth, w.MinHeight
		}
		s, err := ui.NewSurface(width, height, ui.NewTheme(dark))
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		mount := func() {
			t.Helper()
			if err := s.Mount(w.View()); err != nil {
				t.Fatal(err)
			}
			if _, err := s.Render(); err != nil {
				t.Fatal(err)
			}
		}
		mount()
		if dir := os.Getenv("OMNIGO_LAB_SHOTS"); dir != "" && dark {
			img, err := s.Render()
			if err != nil {
				t.Fatal(err)
			}
			f, err := os.Create(filepath.Join(dir, "navigation.png"))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			if err := png.Encode(f, img); err != nil {
				t.Fatal(err)
			}
		}
		r, ok := s.Bounds("nav/map")
		if !ok {
			t.Fatal("map missing")
		}
		cell := min(r.W/15, r.H/7)
		click := func(end string) {
			for _, kind := range []string{"down", end} {
				if err := s.Pointer(ui.PointerEvent{Kind: kind, X: r.X + r.W/2, Y: r.Y + r.H/2 - 2*cell}); err != nil {
					t.Fatal(err)
				}
				mount()
			}
		}
		click("cancel")
		if !s.Focus("nav/next") {
			t.Fatal("cancel changed the map")
		}
		click("up") // Block the sole passage above the gate.
		if s.Focus("nav/next") {
			t.Fatal("follow enabled for unreachable goal")
		}
		click("up")
		if !s.Focus("nav/next") || !s.Focus("nav/map") {
			t.Fatal("route or keyboard unavailable")
		}
		if err := s.Key(ui.KeyEvent{Key: "Right"}); err != nil {
			t.Fatal(err)
		}
		mount()
		moved := false
		for _, node := range s.Accessibility() {
			if node.ID == "nav/status" && node.Value == "最短路线还剩 15 步    ·    视线受阻" {
				moved = true
			}
		}
		if !moved {
			t.Fatal("right arrow did not move the player")
		}
	}
}
