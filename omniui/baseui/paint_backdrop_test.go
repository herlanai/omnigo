package baseui

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"testing"

	xdraw "golang.org/x/image/draw"
)

func TestFilterBackdropKeepsSnapshotBudget(t *testing.T) {
	for _, tc := range []struct {
		w, h, step int
	}{
		{4096, 1, 1},
		{4097, 1, 2},
		{100, 8193, 4},
		{3000, 1500, 2},
	} {
		clip := Rect{W: float64(tc.w), H: float64(tc.h)}
		p := Painter{image: image.NewRGBA(image.Rect(0, 0, tc.w, tc.h)), clip: clip}
		if (p.Snapshot(clip) == nil) != (tc.step > 1) {
			t.Fatalf("Snapshot budget for %v changed", clip)
		}
		calls := 0
		p.FilterBackdrop(clip, func(in *image.NRGBA, step int) *image.NRGBA {
			calls++
			w, h := in.Rect.Dx(), in.Rect.Dy()
			if step != tc.step || w != (tc.w+step-1)/step || h != (tc.h+step-1)/step || w*h > 4194304 || max(w, h) > 4096 {
				t.Fatalf("invalid filtered snapshot %v step %d for %v", in.Rect, step, clip)
			}
			return nil
		})
		if calls != 1 {
			t.Fatalf("filter called %d times", calls)
		}
	}
}

func TestExpandBackdrop2xMatchesBilinear(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 15, 16))
	for y := range 16 {
		for x := range 15 {
			src.SetNRGBA(x, y, color.NRGBA{R: byte(x * 17), G: byte(y * 19), B: byte(x * y * 47), A: 255})
		}
	}
	for _, size := range []image.Point{{1, 1}, {1, 6}, {10, 1}, {12, 13}} {
		crop := src.SubImage(image.Rectangle{Max: size}.Add(image.Pt(1, 2))).(*image.NRGBA)
		area := image.Rectangle{Max: size.Mul(2)}.Add(image.Pt(2, 1))
		want := image.NewRGBA(image.Rect(0, 0, 32, 32))
		got := image.NewRGBA(want.Rect)
		xdraw.ApproxBiLinear.Scale(want, area, crop, crop.Rect, xdraw.Src, nil)
		expandBackdrop2x(got, area, crop)
		for i := range want.Pix {
			if diff := int(got.Pix[i]) - int(want.Pix[i]); diff < -1 || diff > 1 {
				t.Fatalf("area %v, byte %d: got %d, want %d", area, i, got.Pix[i], want.Pix[i])
			}
		}
	}
}

func TestFilterBackdropClipsAtHighDPI(t *testing.T) {
	base := color.RGBA{R: 127, A: 255}
	img := image.NewRGBA(image.Rect(0, 0, 8300, 24))
	draw.Draw(img, img.Rect, image.NewUniform(base), image.Point{}, draw.Src)
	p := Painter{image: img, clip: Rect{X: 1, Y: 1, W: 4100, H: 10}, scale: 2}
	window := Rect{W: 4150, H: 12}
	p.FilterBackdrop(window, func(in *image.NRGBA, step int) *image.NRGBA {
		if step != 2 || in.Rect != image.Rect(0, 0, 2050, 5) || in.NRGBAAt(0, 0) != color.NRGBA(base) {
			t.Fatalf("invalid clipped capture %v at step %d", in.Rect, step)
		}
		draw.Draw(in, in.Rect, image.NewUniform(color.NRGBA{B: 255, A: 255}), image.Point{}, draw.Src)
		return in
	})
	if img.RGBAAt(1, 2) != base || img.RGBAAt(2, 1) != base || img.RGBAAt(8202, 21) != base ||
		img.RGBAAt(2, 2).B != 255 || img.RGBAAt(8201, 21).B != 255 {
		t.Fatal("filter failed to respect the physical clip")
	}
	for _, invalid := range []Rect{{}, {W: math.NaN(), H: 10}, {X: math.Inf(1), W: 4000, H: 1}, {X: 6000, W: 20, H: 20}} {
		p.FilterBackdrop(invalid, func(*image.NRGBA, int) *image.NRGBA {
			t.Fatalf("filter ran for invalid or disjoint area %v", invalid)
			return nil
		})
	}
}

func TestReduceBackdropPreservesPremultipliedColor(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 4, 2))
	img.SetRGBA(0, 0, color.RGBA{R: 255, A: 255})
	img.SetRGBA(1, 1, color.RGBA{B: 255, A: 255})
	reduced := reduceBackdrop(img, img.Rect, 2, 1)
	if reduced.NRGBAAt(0, 0) != (color.NRGBA{R: 128, B: 128, A: 128}) || reduced.NRGBAAt(1, 0) != (color.NRGBA{}) {
		t.Fatalf("incorrect reduced alpha or color: %v", reduced.Pix)
	}
}
