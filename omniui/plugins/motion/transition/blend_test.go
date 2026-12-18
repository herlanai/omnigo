package transition

import (
	"image"
	"image/color"
	"testing"
)

func TestBlend(t *testing.T) {
	prev := image.NewRGBA(image.Rect(0, 0, 4, 2))
	for y := range 2 {
		for x := range 4 {
			prev.SetRGBA(x, y, color.RGBA{R: byte(x + 10), A: 255})
		}
	}
	for _, kind := range []Kind{Fade, Wipe, Slide, Dissolve, Iris, Blinds, Diagonal} {
		for _, progress := range []float64{0, .5, 1} {
			full := image.NewRGBA(image.Rect(0, 0, 7, 3))
			in := full.SubImage(image.Rect(1, 1, 5, 3)).(*image.RGBA)
			for y := range 2 {
				for x := range 4 {
					in.SetRGBA(x+1, y+1, color.RGBA{R: byte(x + 30), A: 255})
				}
			}
			if err := kind.Blend(in, prev, progress); err != nil {
				t.Fatal(err)
			}
			for y := range 2 {
				for x := range 4 {
					got := in.RGBAAt(x+1, y+1).R
					old, next := byte(x+10), byte(x+30)
					ok := progress == 0 && got == old || progress == 1 && got == next
					if progress == .5 {
						switch kind {
						case Fade:
							ok = got == old+10
						case Wipe:
							ok = x < 2 && got == next || x >= 2 && got == old
						case Slide:
							ok = x < 2 && got == old+2 || x >= 2 && got == next-2
						case Iris:
							ok = (x == 1 || x == 2) && got == next || (x == 0 || x == 3) && got == old
						case Blinds:
							ok = x%2 == 0 && got == next || x%2 == 1 && got == old
						case Diagonal:
							ok = x < 3-2*y && got == next || x >= 3-2*y && got == old
						case Dissolve:
							ok = got == old || got == next
						}
					}
					if !ok || full.RGBAAt(5, y+1).A != 0 {
						t.Fatalf("transition %d at %v x=%d got %d", kind, progress, x, got)
					}
				}
			}
		}
	}
	if Fade.Blend(prev, prev, -1) == nil || Kind(99).Blend(prev, prev, 1) == nil {
		t.Fatal("invalid transition")
	}
}
