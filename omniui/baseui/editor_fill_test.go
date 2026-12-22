package baseui

import (
	"bytes"
	"image"
	"image/color"
	"math/rand/v2"
	"testing"
)

func TestEditorTranslucentFillMatchesFractionalRaster(t *testing.T) {
	random := rand.New(rand.NewPCG(307, 624))
	for pass := 0; pass < 300; pass++ {
		a := image.NewRGBA(image.Rect(0, 0, 92, 63))
		b := image.NewRGBA(a.Bounds())
		for i := range a.Pix {
			a.Pix[i] = byte(random.Uint32())
		}
		if pass%3 != 0 {
			for i := 0; i < len(a.Pix); i += 4 {
				if pass%3 == 1 || i%a.Stride < 177 {
					copy(a.Pix[i:i+4], a.Pix[:4])
				}
			}
		}
		copy(b.Pix, a.Pix)
		scale := []float64{.75, 1, 1.25, 1.5, 2, 3}[pass%6]
		clip := Rect{random.Float64() * 15, random.Float64() * 8, 23 + random.Float64()*100, 12 + random.Float64()*63}
		r := Rect{random.Float64()*25 - 8, random.Float64()*18 - 7, random.Float64() * 96, random.Float64() * 65}
		radius := random.Float64() * 38
		ink := color.NRGBA{byte(random.Uint32()), byte(random.Uint32()), byte(random.Uint32()), byte(pass%254 + 1)}
		p := Painter{image: a, clip: clip, scale: scale}
		p.Fill(r, ink, radius)
		p.image = b
		p.rasterSpans(r, func(x, y float64) float64 { return roundedDistance(r, radius, x, y) }, func(float64, float64) color.NRGBA { return ink }, roundedSpan{})
		if !bytes.Equal(a.Pix, b.Pix) {
			t.Fatalf("pass %d, rect %+v clip %+v radius %f dpi %f", pass, r, clip, radius, scale)
		}
	}
}
