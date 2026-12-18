package effects

import (
	"context"
	"errors"
	"image"
	"image/color"
	"math"
	"testing"
)

func TestApplySubimage(t *testing.T) {
	var p Processor
	for _, size := range []int{3, 1, 4} {
		full := image.NewRGBA(image.Rect(0, 0, 8, 7))
		sub := full.SubImage(image.Rect(2, 1, 2+size, 1+size)).(*image.RGBA)
		for y := range size {
			for x := range size {
				sub.SetRGBA(2+x, 1+y, color.RGBA{R: 80, A: 160})
			}
		}
		if err := p.Apply(t.Context(), sub, Settings{Blur: 2, Exposure: 1}); err != nil {
			t.Fatal(err)
		}
		for y := range 7 {
			for x := range 8 {
				want := color.RGBA{}
				if image.Pt(x, y).In(sub.Rect) {
					want = color.RGBA{R: 160, A: 160}
				}
				if got := full.RGBAAt(x, y); got != want {
					t.Fatalf("pixel (%d,%d)=%v, want %v", x, y, got, want)
				}
			}
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := p.Apply(ctx, image.NewRGBA(image.Rect(0, 0, 1, 1)), Settings{}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if (Settings{Exposure: math.NaN()}).Validate() == nil {
		t.Fatal("NaN exposure")
	}
}
