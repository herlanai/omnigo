package gpu

import (
	"image"
	"image/color"
	"math"
	"testing"
)

type fakeRenderer struct{ closed int }

func (f *fakeRenderer) render(w, h int, _ []fill) (*image.RGBA, error) {
	return image.NewRGBA(image.Rect(0, 0, w, h)), nil
}
func (f *fakeRenderer) close() { f.closed++ }
func TestGeometryBudgetAndLifetime(t *testing.T) {
	b := &fakeRenderer{}
	d := &Device{backend: b}
	for _, r := range []Rect{{Width: -1}, {X: float32(math.NaN())}} {
		if _, err := d.Render(1, 1, color.NRGBA{}, []Rect{r}); err == nil {
			t.Fatal("invalid geometry")
		}
	}
	if _, err := d.Render(16000, 16000, color.NRGBA{}, nil); err == nil {
		t.Fatal("budget")
	}
	d.Close()
	d.Close()
	if b.closed != 1 {
		t.Fatal("double release")
	}
	if _, err := d.Render(1, 1, color.NRGBA{}, nil); err == nil {
		t.Fatal("closed render")
	}
}

func TestLayerValidationAndPacking(t *testing.T) {
	d := &Device{backend: &fakeRenderer{}}
	defer d.Close()
	for _, r := range []float32{-1, float32(math.NaN()), float32(math.Inf(1))} {
		if _, err := d.RenderLayers(1, 1, color.NRGBA{}, []Layer{{Radius: r}}); err == nil {
			t.Fatal("invalid radius", r)
		}
	}
	end := color.NRGBA{B: 255, A: 255}
	_, err := d.RenderLayers(8, 8, color.NRGBA{}, []Layer{{Rect: Rect{Width: 8, Height: 6, Color: color.NRGBA{R: 255, A: 255}}, Radius: 100, Bottom: &end}})
	if err != nil || d.fills[1].Style[0] != 3 || d.fills[1].Bottom[2] != 1 {
		t.Fatal("layer packing", err)
	}
}
