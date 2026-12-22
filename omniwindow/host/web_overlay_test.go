package host

import (
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"testing"
)

func TestVisiblePageRects(t *testing.T) {
	clip := ui.Rect{X: 10, Y: 10, W: 120, H: 95}
	holes := []ui.Rect{{X: 20, Y: 0, W: 50, H: 50}, {X: 40, Y: 20, W: 85, H: 64}, {X: 0, Y: 45, W: 22, H: 46}}
	parts := visiblePageRects(clip, holes)
	for x := 0.; x < 144; x++ {
		for y := 0.; y < 110; y++ {
			visible := clip.Contains(x, y)
			for _, h := range holes {
				visible = visible && !h.Contains(x, y)
			}
			n := 0
			for _, r := range parts {
				if r.Contains(x, y) {
					n++
				}
			}
			if n > 1 || (n == 1) != visible {
				t.Fatalf("at %v,%v got %d layers", x, y, n)
			}
		}
	}
}
