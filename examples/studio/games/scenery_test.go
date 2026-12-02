package games

import (
	"crypto/sha256"
	"image"
	"testing"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

// Compare only the playfield. Changes to descriptive text or button focus
// cannot make these checks pass.
func TestStateChangesReachPlayfield(t *testing.T) {
	for _, tc := range []struct {
		name          string
		new           func() Session
		field, action string
	}{
		{"cargo", warehouse, "board", "cell/7"},
		{"fairway", golf, "stage", "club/7"},
		{"fort", defense, "stage", "build"},
		{"market", market, "stage", "buy"},
		{"duel", duel, "stage", "attack"},
		{"lighthouse", signal, "stage", "visit/仓房"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, err := ui.NewSurface(640, 620, ui.NewTheme(false))
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			view := tc.new()
			mount := func() {
				t.Helper()
				if err := s.Mount(view()); err != nil {
					t.Fatal(err)
				}
			}
			digest := func() [32]byte {
				frame, err := s.Render()
				if err != nil {
					t.Fatal(err)
				}
				r, ok := s.Bounds(tc.field)
				if !ok {
					t.Fatal(tc.field)
				}
				rect := image.Rect(int(r.X), int(r.Y), int(r.X+r.W), int(r.Y+r.H)).Intersect(frame.Bounds())
				h := sha256.New()
				for y := rect.Min.Y; y < rect.Max.Y; y++ {
					i := frame.PixOffset(rect.Min.X, y)
					h.Write(frame.Pix[i : i+rect.Dx()*4])
				}
				var sum [32]byte
				copy(sum[:], h.Sum(nil))
				return sum
			}
			mount()
			before := digest()
			if !s.Focus(tc.action) {
				t.Fatal(tc.action)
			}
			if err := s.Key(ui.KeyEvent{Key: "Enter"}); err != nil {
				t.Fatal(err)
			}
			mount()
			s.Advance(0)
			s.Advance(250 * time.Millisecond)
			if before == digest() {
				t.Fatal("playfield did not change")
			}
		})
	}
}
