package nativewindow

import (
	"image"
	"image/color"
	"image/draw"
	"testing"
)

func TestAspectFitWindowIcon(t *testing.T) {
	src := image.NewNRGBA(image.Rect(3, 4, 19, 12))
	draw.Draw(src, src.Bounds(), image.NewUniform(color.NRGBA{G: 255, A: 255}), image.Point{}, draw.Src)
	out := iconAt(src, 32)
	for y := range 32 {
		for x := range 32 {
			pixel := out.NRGBAAt(x, y)
			if (y < 8 || y >= 24) && pixel.A != 0 || y >= 8 && y < 24 && (pixel.G != 255 || pixel.A != 255) {
				t.Fatalf("pixel %d,%d = %v", x, y, pixel)
			}
		}
	}
}
