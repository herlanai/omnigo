package gpu

import (
	"image"
	"math"
	"testing"

	"github.com/herlanai/omnigo/omniui/baseui/internal/paintcmd"
)

func TestMaterialValidation(t *testing.T) {
	var scratch controlScratch
	valid := paintcmd.Command{Kind: paintcmd.Glass, Box: [4]float32{0, 0, 16, 16}, Width: 1, Stride: 16, Rows: 16}
	f := paintcmd.Frame{Commands: []paintcmd.Command{valid}}
	if err := scratch.pack(16, 16, f); err == nil {
		t.Fatal("glass accepted without backdrop")
	}
	f.Backdrop = true
	if err := scratch.pack(16, 16, f); err != nil {
		t.Fatal(err)
	}
	for _, modify := range []func(*paintcmd.Command){
		func(c *paintcmd.Command) { c.Offset = -1 },
		func(c *paintcmd.Command) { c.Samples = image.Rect(0, 0, 8, 8) },
		func(c *paintcmd.Command) { c.Stride = 17 },
		func(c *paintcmd.Command) { c.Blur = 32 },
		func(c *paintcmd.Command) { c.Vertices = make([][2]float32, 2) },
	} {
		c := valid
		modify(&c)
		f.Commands[0] = c
		if err := scratch.pack(16, 16, f); err == nil {
			t.Fatal("invalid pane accepted", c)
		}
	}
	for _, bad := range []paintcmd.Fragment{
		nil, {{paintcmd.Add, 0}, {0, 0}, {0, 0}, {0, 0}, {0, 0}, {0, 0}},
		{{paintcmd.Sin, 0}, {0, 0}, {0, 0}, {0, 0}, {0, 0}},
		{{0, 0}, {0, 0}, {0, 0}, {0, float32(math.NaN())}},
		{{0, 0}, {0, 0}, {0, 0}, {100, 0}},
		{{0, 0}, {0, 0}, {0, 0}, {1.5, 0}},
		make(paintcmd.Fragment, paintcmd.MaxFragmentOps+1),
	} {
		f.Commands[0] = paintcmd.Command{Kind: paintcmd.Shader, Box: valid.Box, Width: 1, Vertices: bad}
		if err := scratch.pack(16, 16, f); err == nil {
			t.Fatal("invalid program accepted", bad)
		}
	}
}

type backdropRecorder struct{ fakeRenderer }

func (*backdropRecorder) renderBackdrop(*image.RGBA, []fill) error { return nil }

func TestBackdropLifetime(t *testing.T) {
	d := &Device{backend: &backdropRecorder{}}
	defer d.Close()
	dst := image.NewRGBA(image.Rect(0, 0, 16, 16))
	save := func() {
		if err := d.RenderControls(dst, paintcmd.Frame{SaveBackdrop: true}); err != nil {
			t.Fatal(err)
		}
	}
	bg := paintcmd.Frame{Backdrop: true}
	save()
	d.Trim()
	if err := d.RenderControls(dst, bg); err == nil {
		t.Fatal("stale backdrop after trim")
	}
	save()
	if err := d.RenderControls(image.NewRGBA(image.Rect(0, 0, 20, 20)), bg); err == nil {
		t.Fatal("wrong size accepted")
	}
	save()
	if err := d.RenderControls(dst, bg); err != nil {
		t.Fatal(err)
	}
	if err := d.RenderControls(dst, bg); err == nil {
		t.Fatal("backdrop accepted twice")
	}
	var history damageHistory
	for i, f := range []paintcmd.Frame{bg, bg, {}, {}} {
		dirty := history.update(dst.Rect, f, nil)
		if i < 3 && dirty != dst.Rect || i == 3 && !dirty.Empty() {
			t.Fatalf("pass %d: dirty %v", i, dirty)
		}
	}
}
