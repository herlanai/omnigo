package demos

import (
	"image"
	"os"
	"runtime"
	"testing"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/baseui/gpu"
)

// Use a single mount so that randomized boards are identical for both draws.
func TestControlGalleryGPU(t *testing.T) {
	if os.Getenv("OMNIGO_TEST_CONTROL_GPU") != "1" {
		t.Skip("requires native GPU")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	device, err := gpu.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer device.Close()
	worst := 0
	for _, id := range IDs {
		for _, dark := range []bool{false, true} {
			delta := galleryDelta(t, device, id, dark)
			worst = max(worst, delta)
		}
	}
	t.Logf("%d demos, both themes, maximum channel difference %d", len(IDs), worst)
}
func galleryDelta(t *testing.T, device *gpu.Device, id string, dark bool) int {
	t.Helper()

	s, err := ui.NewSurface(720, 680, ui.NewTheme(dark))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	d := New(id)
	defer d.Close()
	if err = s.Mount(d.View()); err != nil {
		t.Fatal(id, err)
	}
	render := func(renderer ui.Renderer) *image.RGBA {
		t.Helper()
		// Game Lab appends a trail sample during paint even at a fixed clock.
		if d.gameControl != nil && d.gameControl.lab != nil {
			d.gameControl.lab.trail.Reset()
		}
		s.SetRenderer(renderer)
		img, err := s.Render()
		if err != nil {
			t.Fatal(id, err)
		}
		return img
	}
	cpu, out := render(nil), render(device)
	worst, at, n := 0, 0, 0
	for i, v := range cpu.Pix {
		delta := int(v) - int(out.Pix[i])
		delta = max(delta, -delta)
		if delta > worst {
			worst, at = delta, i
		}
		if delta > 2 {
			n++
		}
	}
	if n != 0 {
		x, y := at%cpu.Stride/4, at/cpu.Stride
		t.Errorf("%s dark=%t: %d bytes differ >2, max %d at %d,%d CPU %v GPU %v", id, dark, n, worst, x, y, cpu.RGBAAt(x, y), out.RGBAAt(x, y))
	}
	return worst
}
