package baseui

import (
	"image/color"
	"testing"
)

func TestShadeShadowFractionalFaceAndClip(t *testing.T) {
	s := surface(t)
	paint := func(p *Painter, a SurfaceAppearance) bool {
		p.ShadeShadow(a.Bounds, 4, 4, func(x, y float64) color.NRGBA { return color.NRGBA{R: 255, A: 255} })
		p.Fill(a.Bounds, color.NRGBA{G: 255, A: 255}, 4)
		return true
	}
	button := Button("button", "", nil).WithSurfacePainter(paint, false).Width(56.7).Height(28)
	root := Column("root", Row("bar", button).Width(60)).Padding(21.9)
	mount(t, s, root)
	for _, scale := range []float64{1, 1.25, 2} {
		img, err := s.RenderScaled(scale, nil)
		if err != nil {
			t.Fatal(err)
		}
		r, _ := s.Bounds("button")
		x, y := int((r.X+r.W+1)*scale), int((r.Y+14)*scale)
		if c := img.RGBAAt(x, y); c.R != 255 || c.G != 0 {
			t.Fatal("cut shadow at fractional width", scale, c)
		}
	}
	mount(t, s, Column("outside", ScrollArea("clip", &ScrollState{}, Row("bar", button).Width(60)).Width(80)).Padding(21.9))
	img, err := s.Render()
	if err != nil {
		t.Fatal(err)
	}
	if c := img.RGBAAt(19, 36); c.R == 255 && c.G == 0 {
		t.Fatal("escaped scroll viewport")
	}
}
