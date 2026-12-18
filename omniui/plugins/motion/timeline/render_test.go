package timeline

import (
	"context"
	"image"
	"image/color"
	"os"
	"testing"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/baseui/gpu"
	"github.com/herlanai/omnigo/omniui/plugins/motion/animation"
	"github.com/herlanai/omnigo/omniui/plugins/motion/effects"
	"github.com/herlanai/omnigo/omniui/plugins/motion/transition"
)

func renderFrame(ctx context.Context, c Composition, i int) (*image.RGBA, error) {
	r, err := NewRenderer(c)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return r.Render(ctx, i, 1)
}
func movie() Composition {
	return Composition{Width: 96, Height: 54, FPS: 30, Frames: 30, Scale: 2, Draw: func(p *ui.Painter, f animation.Frame) {
		p.Fill(ui.Rect{W: float64(f.Width), H: float64(f.Height)}, color.NRGBA{R: uint8(f.Position * 8), A: 255}, 0)
	}}
}
func TestSeekAndSamples(t *testing.T) {
	c := movie()
	r, err := NewRenderer(c)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	for _, i := range []int{5, 19, 5} {
		img, err := r.Render(t.Context(), i, 2)
		if err != nil {
			t.Fatal(err)
		}
		if img.Bounds() != image.Rect(0, 0, 96, 54) || img.RGBAAt(95, 53).R != uint8(i*8+2) {
			t.Fatalf("frame %d: %v", i, img.RGBAAt(95, 53))
		}
	}
	r.Close()
	if _, err = r.Render(t.Context(), 0, 1); err == nil {
		t.Fatal("accepted closed renderer")
	}
	c.Draw = nil
	c.View = func(f animation.Frame) *ui.Element {
		return ui.Column("ui", ui.Text("text", "Omni")).PaintSurface(func(p *ui.Painter, r ui.Rect) {
			if p.Now() != f.Time {
				t.Error("clock")
			}
		})
	}
	for _, i := range []int{29, 1} {
		if _, err := renderFrame(t.Context(), c, i); err != nil {
			t.Fatal(err)
		}
	}
}

func TestScenes(t *testing.T) {
	c := movie()
	c.Frames = 0
	c.Scenes = []Scene{{Frames: 3, Draw: c.Draw}, {Frames: 3, Overlap: 1, Draw: func(p *ui.Painter, f animation.Frame) { p.Fill(p.Clip(), color.NRGBA{B: 200, A: 255}, 0) }}}
	c.Draw = nil
	for _, kind := range []transition.Kind{transition.Fade, transition.Wipe} {
		c.Scenes[1].Transition = kind
		img, err := renderFrame(t.Context(), c, 2)
		if err != nil {
			t.Fatal(err)
		}
		if kind == transition.Fade && img.RGBAAt(0, 0) != (color.RGBA{R: 8, B: 100, A: 255}) {
			t.Fatal(img.RGBAAt(0, 0))
		}
		if kind == transition.Wipe && (img.RGBAAt(0, 0).B != 200 || img.RGBAAt(95, 0).R != 16) {
			t.Fatal("wipe")
		}
	}
	c.Scenes[1].Overlap = 3
	if _, err := NewRenderer(c); err == nil {
		t.Fatal("overlap")
	}
}
func TestLayersAndEffects(t *testing.T) {
	c := movie()
	blue := image.NewRGBA(image.Rect(0, 0, 1, 1))
	blue.SetRGBA(0, 0, color.RGBA{B: 200, A: 255})
	c.Layers = []Layer{
		{Start: 3, Frames: 4, Offset: 5, Rect: ui.Rect{W: 20, H: 20}, Bitmap: func(_ context.Context, i int) (image.Image, error) {
			if i != 5 {
				t.Fatal(i)
			}
			return blue, nil
		}},
		{Start: 3, Frames: 4, Draw: func(p *ui.Painter, f animation.Frame) { p.Fill(ui.Rect{W: 8, H: 8}, color.NRGBA{G: 100, A: 255}, 0) }},
	}
	for _, i := range []int{3, 7, 3} {
		img, err := renderFrame(t.Context(), c, i)
		if err != nil {
			t.Fatal(err)
		}
		if i == 3 && (img.RGBAAt(0, 0).G != 100 || img.RGBAAt(20, 20).B != 200 || img.RGBAAt(90, 20).R != 24) {
			t.Fatal("layer order")
		}
		if i == 7 && img.RGBAAt(0, 0).R != 56 {
			t.Fatal("end not exclusive")
		}
	}
	c.Effects = effects.Settings{Blur: 3, Saturation: -1, Exposure: 1, Vignette: .1}
	img, err := renderFrame(t.Context(), c, 3)
	if err != nil {
		t.Fatal(err)
	}
	v := img.RGBAAt(15, 15)
	if v.R != v.G || v.R != v.B || v.R == 0 || v.A != 255 || v == img.RGBAAt(2, 2) {
		t.Fatal(v)
	}
	c.Effects.Blur = -1
	if _, err = NewRenderer(c); err == nil {
		t.Fatal("negative blur")
	}
}

func TestNativeComposite(t *testing.T) {
	if os.Getenv("OMNIGO_NATIVE_TEST") != "1" {
		t.Skip("requires GPU")
	}
	dev, err := gpu.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer dev.Close()
	c := movie()
	layer := image.NewNRGBA(image.Rect(0, 0, 96, 54))
	for i := 0; i < len(layer.Pix); i += 4 {
		layer.Pix[i+2] = 200
		layer.Pix[i+3] = 128
	}
	var accelerated bool
	c.Layers = []Layer{{Frames: 30, Bitmap: func(context.Context, int) (image.Image, error) { return layer, nil }}, {Frames: 30, Draw: func(p *ui.Painter, f animation.Frame) { accelerated = p.Accelerated() }}}
	cpu, err := renderFrame(t.Context(), c, 10)
	if err != nil {
		t.Fatal(err)
	}
	c.Backend = dev
	hardware, err := renderFrame(t.Context(), c, 10)
	if err != nil {
		t.Fatal(err)
	}
	if !accelerated {
		t.Fatal("silent fallback")
	}
	for i, pixel := range hardware.Pix {
		if d := int(pixel) - int(cpu.Pix[i]); d > 1 || d < -1 {
			t.Fatalf("byte %d: got %d want %d", i, pixel, cpu.Pix[i])
		}
	}
}

func TestPlaybackAndPose(t *testing.T) {
	c := movie()
	red := image.NewRGBA(image.Rect(2, 2, 6, 4))
	for i := 0; i < len(red.Pix); i += 4 {
		red.Pix[i] = 200
		red.Pix[i+3] = 255
	}
	index := -1
	c.Layers = []Layer{{Offset: 6, Frames: 20, Playback: Playback{Rate: .5, Length: 3, Reverse: true, Loop: true}, Bitmap: func(_ context.Context, i int) (image.Image, error) { index = i; return red, nil }, Transform: func(f animation.Frame) Pose { return Pose{Opacity: .5, Fit: Contain} }}}
	for i, want := range []int{8, 8, 7, 7, 6, 6, 8} {
		img, err := renderFrame(t.Context(), c, i)
		if err != nil || index != want {
			t.Fatal(i, index, err)
		}
		if got := img.RGBAAt(45, 25).R; got < 99 || got > 130 {
			t.Fatal(got)
		}
		if img.RGBAAt(40, 0).R != byte(i*8) {
			t.Fatal("contain")
		}
	}
	c.Layers[0].Playback.Length = 0
	if _, err := NewRenderer(c); err == nil {
		t.Fatal("accepted unbounded reverse")
	}
}
