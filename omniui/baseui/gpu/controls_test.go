package gpu

import (
	"image"
	"image/color"
	"math"
	"testing"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/baseui/internal/paintcmd"
)

func TestControlTiles(t *testing.T) {
	var s controlScratch
	f := paintcmd.Frame{}
	for i := range 20 {
		c := paintcmd.Command{Box: [4]float32{0, 0, 32, 16}, Clip: [4]float32{0, 0, 32, 16}}
		if i%2 == 0 {
			c.Clip[0] = 16
		}
		f.Commands = append(f.Commands, c)
	}
	if err := s.pack(32, 16, f); err != nil {
		t.Fatal(err)
	}
	if s.data[1].Bounds != ([4]float32{0, 10, 43}) || s.data[2].Bounds != ([4]float32{10, 30, 43}) {
		t.Fatal("tile ranges", s.data[1:3])
	}
	if s.data[43].Bounds != ([4]float32{5, 9, 13, 17}) || s.data[44].Bounds != ([4]float32{15, 17, 19, 21}) {
		t.Fatal("paint order", s.data[43:])
	}
	for _, bad := range []paintcmd.Command{
		{Kind: paintcmd.Bitmap, Stride: 2, Rows: 1},
		{Kind: paintcmd.Glyph, Stride: 1, Rows: 1, Offset: -4},
		{Width: float32(math.NaN())},
		{Kind: 99},
	} {
		if err := s.pack(10, 10, paintcmd.Frame{Atlas: make([]byte, 4), Commands: []paintcmd.Command{bad}}); err == nil {
			t.Fatal("bad command accepted", bad)
		}
	}
}
func TestControlRendererClosed(t *testing.T) {
	d := &Device{backend: &fakeRenderer{}}
	d.Close()
	s, err := ui.NewSurface(64, 64, ui.NewTheme(false))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.SetRenderer(d)
	if _, err = s.Render(); err == nil {
		t.Fatal("closed device accepted")
	}
	s.SetRenderer(nil)
	if _, err = s.Render(); err != nil {
		t.Fatal(err)
	}
}
func checkControlPixels(t *testing.T, d *Device) {
	t.Helper()
	for _, dark := range []bool{false, true} {
		s, err := ui.NewSurface(319, 257, ui.NewTheme(dark))
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		src := image.NewNRGBA(image.Rect(3, 2, 12, 8))
		for y := 2; y < 8; y++ {
			for x := 3; x < 12; x++ {
				src.SetNRGBA(x, y, color.NRGBA{uint8(x * 20), uint8(y * 23), 33, uint8(25*x - 25)})
			}
		}
		canvas := ui.Canvas("art", "art", func(p *ui.Painter, r ui.Rect) {
			p = p.Clipped(ui.Rect{X: r.X + 1.25, Y: r.Y + 0.25, W: r.W - 2, H: r.H - 1})
			ink := color.NRGBA{31, 125, 205, 181}
			box := ui.Rect{X: r.X + 2, Y: r.Y + 3, W: 92, H: 41}
			p.Shadow(box, 9, 2, 2, color.NRGBA{A: 67})
			p.FillCorners(box, ink, [4]float64{12, 2, 7, 0})
			p.StrokeCorners(box, p.Theme().Text, [4]float64{12, 2, 7, 0}, 1.25)
			p.Line(r.X+100, r.Y+35, r.X+40, r.Y, 3, ink)
			p.Line(r.X+20, r.Y+20, r.X+20, r.Y+20, 5, ink)
			p.Image(ui.Rect{X: r.X + 110, Y: r.Y, W: 54, H: 36}, src, 9)
			p.Text(r.X+167, r.Y+23, "AV Ω界", ink)
		}).Height(54)
		root := ui.Column("root", canvas, ui.Button("button", "Click me", nil), ui.Input("input", "Input", ui.NewTextBuffer("Input")), ui.Switch("toggle", "Switch", true, nil), ui.Progress("bar", "Progress", 0.54)).Padding(8).Gap(6)
		if err = s.Mount(root); err != nil {
			t.Fatal(err)
		}
		s.Focus("input")
		for _, scale := range []float64{1, 1.25, 2, 1.5} {
			s.SetRenderer(nil)
			want, err := s.RenderScaled(scale, nil)
			if err != nil {
				t.Fatal(err)
			}
			s.SetRenderer(d)
			got, err := s.RenderScaled(scale, nil)
			if err != nil {
				t.Fatal(err)
			}
			comparePixels(t, got, want, scale, dark)
		}
	}
	// Snapshot and user-defined Go pixel shaders must see all preceding draws.
	s, err := ui.NewSurface(40, 40, ui.NewTheme(false))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	calls := 0
	if err = s.Mount(ui.Canvas("test", "test", func(p *ui.Painter, r ui.Rect) {
		calls++
		p.Fill(r, color.NRGBA{R: 255, A: 255}, 0)
		if p.Snapshot(r).NRGBAAt(1, 1) != (color.NRGBA{R: 255, A: 255}) {
			t.Error("missing prior draw")
		}
		p.ShadeRounded(r, 0, func(_, _, _ float64) color.NRGBA { return color.NRGBA{G: 255, A: 255} })
		p.Fill(ui.Rect{W: 8, H: 8}, color.NRGBA{B: 255, A: 255}, 0)
	}).Width(40).Height(40)); err != nil {
		t.Fatal(err)
	}
	s.SetRenderer(d)
	out, err := s.Render()
	if err != nil || calls != 1 || out.RGBAAt(1, 1).B != 255 || out.RGBAAt(16, 16).G != 255 {
		t.Fatalf("barrier failed %v, calls %d", err, calls)
	}
}
func comparePixels(t *testing.T, got, want *image.RGBA, scale float64, dark bool) {
	t.Helper()
	worst, at, n := 0, 0, 0
	for i, v := range want.Pix {
		diff := int(v) - int(got.Pix[i])
		diff = max(diff, -diff)
		if diff > worst {
			worst, at = diff, i
		}
		if diff > 2 {
			n++
		}
	}
	if n > 0 {
		x, y := at%want.Stride/4, at/want.Stride
		t.Errorf("dark=%v scale=%v: %d bytes differ >2, max %d at (%d,%d) gpu=%v cpu=%v", dark, scale, n, worst, x, y, got.RGBAAt(x, y), want.RGBAAt(x, y))
	}
}

func checkPathPixels(t *testing.T, d *Device) {
	t.Helper()
	s, err := ui.NewSurface(367, 320, ui.NewTheme(false))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	src := image.NewRGBA(image.Rect(0, 0, 8, 6))
	for y := range 6 {
		for x := range 8 {
			src.SetRGBA(x, y, color.RGBA{uint8(x * 20), uint8(y * 20), 33, 189})
		}
	}
	for _, curve := range []ui.ChartCurve{ui.CurveLinear, ui.CurveMonotone, ui.CurveStepAfter, ui.CurveStepBefore, ui.CurveStep} {
		chart := ui.Chart("c", []string{"A", "B", "C", "D", "E"}, []ui.ChartSeries{{Values: []float64{-10, 30, 14, 20, 5}, Color: color.NRGBA{52, 98, 213, 157}}}, &ui.ChartState{Selected: -1}, ui.ChartOptions{Kind: ui.ChartArea, Height: 196, Curve: curve})
		if err = s.Mount(ui.Column("root", chart, ui.Rating("stars", "rating", 3, 5, nil), ui.Avatar("avatar", "", src)).Gap(8)); err != nil {
			t.Fatal(err)
		}
		s.SetRenderer(nil)
		want, err := s.RenderScaled(1.5, nil)
		if err != nil {
			t.Fatal(err)
		}
		s.SetRenderer(d)
		got, err := s.RenderScaled(1.5, nil)
		if err != nil {
			t.Fatal(err)
		}
		comparePixels(t, got, want, 1.5, false)
	}
}

func TestDamageTracksBorrowedAtlasAndPaths(t *testing.T) {
	var h damageHistory
	f := paintcmd.Frame{Atlas: []byte{10, 0, 0, 0}, Commands: []paintcmd.Command{
		{Kind: paintcmd.Glyph, Stride: 1, Rows: 1},
		{Kind: paintcmd.Polyline, Vertices: [][2]float32{{1, 1}, {2, 2}}},
	}}
	tiles := []image.Rectangle{image.Rect(0, 0, 1, 1), image.Rect(2, 2, 3, 3)}
	bounds := image.Rect(0, 0, 43, 44)
	check := func(want image.Rectangle) {
		t.Helper()
		if got := h.update(bounds, f, tiles); got != want {
			t.Fatalf("damage %v want %v", got, want)
		}
	}
	check(bounds)
	check(image.Rectangle{})
	f.Atlas[0]++
	check(image.Rect(0, 0, 16, 16))
	f.Commands[1].Vertices[1][0]++
	check(image.Rect(32, 32, 43, 44))
	f.Commands = f.Commands[:1]
	tiles = tiles[:1]
	check(image.Rect(32, 32, 43, 44))
	f.Background.R++
	check(bounds)
	bounds.Max.X++
	check(bounds)
}

func TestCompactTileOffsets(t *testing.T) {
	var compact = controlScratch{compact: true}
	var plain controlScratch
	for _, width := range []int{16, 240, 256, 257, 511, 1024, 91} {
		f := paintcmd.Frame{}
		for i := 0; i < width; i += 11 {
			f.Commands = append(f.Commands, paintcmd.Command{Box: [4]float32{float32(i), 0, 7, 19}, Clip: [4]float32{0, 0, float32(width), 32}})
		}
		for _, s := range []*controlScratch{&plain, &compact} {
			if err := s.pack(width, 32, f); err != nil {
				t.Fatal(err)
			}
		}
		offset := func(i int) float32 {
			slot := compact.data[1+i/16]
			return [4][4]float32{slot.Bounds, slot.Color, slot.Bottom, slot.Style}[(i/4)%4][i%4]
		}
		for i := range plain.tiles {
			r := plain.data[1+i].Bounds
			if offset(i) != r[0] || offset(i+1) != r[1] {
				t.Fatal("mismatched tile", i, width)
			}
		}
		if int(compact.data[0].Style[2]) != 1+(len(plain.tiles)+16)/16+2*len(f.Commands) {
			t.Fatal("index table")
		}
	}
}
