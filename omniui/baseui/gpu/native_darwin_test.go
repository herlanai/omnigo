//go:build darwin && !ios && (amd64 || arm64)

package gpu

import (
	"image"
	"image/color"
	"os"
	"runtime"
	"structs"
	"testing"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	ui "github.com/herlanai/omnigo/omniui/baseui"
)

func TestMetalNativePixels(t *testing.T) {
	if os.Getenv("OMNIGO_NATIVE_TEST") != "1" {
		t.Skip("explicit native Metal test")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	d, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	checkNativePixels(t, d)
}

func TestMetalDrawableDamage(t *testing.T) {
	if os.Getenv("OMNIGO_NATIVE_TEST") != "1" {
		t.Skip("explicit native Metal test")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if _, err := purego.Dlopen("/System/Library/Frameworks/QuartzCore.framework/QuartzCore", purego.RTLD_GLOBAL|purego.RTLD_LAZY); err != nil {
		t.Fatal(err)
	}
	pool := objc.ID(objc.GetClass("NSAutoreleasePool")).Send(sel("new"))
	defer pool.Send(sel("drain"))
	d, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	layer := objc.ID(objc.GetClass("CAMetalLayer")).Send(sel("layer"))
	layer.Send(sel("setFramebufferOnly:"), false)
	type size struct {
		_             structs.HostLayout
		Width, Height float64
	}
	layer.Send(sel("setDrawableSize:"), size{Width: 96, Height: 64})
	s, err := ui.NewSurface(96, 64, ui.NewTheme(false))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.SetRenderer(d)
	x := 36.0
	if err = s.Mount(ui.Canvas("probe", "probe", func(p *ui.Painter, r ui.Rect) {
		p.Fill(r, color.NRGBA{G: 120, A: 255}, 0)
		p.Fill(ui.Rect{X: x, Y: 20, W: 5, H: 5}, color.NRGBA{R: 200, A: 255}, 0)
	}).Width(96).Height(64)); err != nil {
		t.Fatal(err)
	}
	dst := image.NewRGBA(image.Rect(0, 0, 96, 64))
	m := d.backend.(*metal)
	for i, want := range []image.Rectangle{dst.Rect, image.Rect(32, 16, 64, 32), {}, dst.Rect} {
		if i == 3 {
			d.Trim()
			if m.output.handle != 0 || m.slots[0].input.handle != 0 || !m.history.bounds.Empty() {
				t.Fatal("idle buffers retained")
			}
		}
		if i == 1 {
			x = 52
		}
		direct, err := d.WithMetalLayer(uintptr(layer), func() error { return s.RenderScaledInto(dst, 1, nil) })
		if err != nil || !direct || m.damage != want {
			t.Fatalf("pass %d direct=%v damage=%v err=%v", i, direct, m.damage, err)
		}
		if dst.Pix[3] != 0 {
			t.Fatal("direct frame copied back")
		}
		if err := m.drain(); err != nil {
			t.Fatal(err)
		}
		// Only this test maps the retained composite to check old and new ink.
		pixels := unsafe.Slice((*color.RGBA)(objc.Send[unsafe.Pointer](m.output.handle, sel("contents"))), 96*64)
		if pixels[21*96+int(x)].R != 200 || (i > 0 && pixels[21*96+36].G != 120) {
			t.Fatal("stale pixels", i)
		}
	}

	// A plain direct pass never needs a CPU pixel plane. The surface can
	// still materialize a readback on demand without rerunning callbacks.
	calls := 0
	var snap bool
	var snapshot *image.NRGBA
	if err = s.Mount(ui.Canvas("lazy", "lazy", func(p *ui.Painter, r ui.Rect) {
		calls++
		p.Fill(r, color.NRGBA{G: 144, A: 255}, 0)
		if snap {
			snapshot = p.Snapshot(ui.Rect{W: 8, H: 8})
			p.Fill(ui.Rect{W: 4, H: 4}, color.NRGBA{R: 190, A: 255}, 0)
		}
	}).Width(96).Height(64)); err != nil {
		t.Fatal(err)
	}
	render := func(expectDirect bool) *image.RGBA {
		t.Helper()
		var img *image.RGBA
		before := calls
		direct, err := d.WithMetalLayer(uintptr(layer), func() error {
			var e error
			img, e = s.RenderWindow(1)
			return e
		})
		if err != nil || direct != expectDirect || calls != before+1 || d.DirectWindowActive() {
			t.Fatalf("direct %v callbacks %d error %v", direct, calls-before, err)
		}
		if err := m.drain(); err != nil {
			t.Fatal(err)
		}
		return img
	}
	if render(true) != nil || render(true) != nil {
		t.Fatal("unnecessary CPU target")
	}
	snap = true
	render(true)
	if snapshot == nil || snapshot.NRGBAAt(2, 2).G != 144 {
		t.Fatal("missing snapshot")
	}
	snap = false
	layer.Send(sel("setDrawableSize:"), size{Width: 80, Height: 60})
	if img := render(false); img == nil || img.RGBAAt(1, 1).G != 144 {
		t.Fatal("missing fallback")
	}
	layer.Send(sel("setDrawableSize:"), size{Width: 96, Height: 64})
	if err = s.Mount(ui.Canvas("probe", "probe", func(p *ui.Painter, r ui.Rect) {
		p.Fill(r, color.NRGBA{G: 120, A: 255}, 0)
		p.Fill(ui.Rect{X: x, Y: 20, W: 5, H: 5}, color.NRGBA{R: 200, A: 255}, 0)
	}).Width(96).Height(64)); err != nil {
		t.Fatal(err)
	}
	// Reuse all three input slots without draining between submissions.
	for i := range 8 {
		x = float64(16 + 4*i)
		direct, err := d.WithMetalLayer(uintptr(layer), func() error { return s.RenderScaledInto(dst, 1, nil) })
		if err != nil || !direct {
			t.Fatalf("async pass %d: %v", i, err)
		}
	}
	// A synchronous read must observe the latest paint and drain the ring.
	if err := s.RenderScaledInto(dst, 1, nil); err != nil {
		t.Fatal(err)
	}
	if dst.RGBAAt(44, 21).R != 200 || dst.RGBAAt(16, 21).G != 120 {
		t.Fatal("readback after asynchronous frames")
	}
	for _, slot := range m.slots {
		if slot.command != 0 {
			t.Fatal("pending command after readback")
		}
	}
	// Multiple, overlapping lenses must stay resident even when the final
	// destination has no CPU pixels. Map only the test's completed output.
	pane, tick := materialScene(t, 96, 64, "Layers")
	for i := range 3 {
		*tick = i
		pane.SetRenderer(nil)
		want, err := pane.Render()
		if err != nil {
			t.Fatal(err)
		}
		pane.SetRenderer(d)
		direct, err := d.WithMetalLayer(uintptr(layer), func() error {
			img, err := pane.RenderWindow(1)
			if img != nil {
				t.Error("unnecessary CPU target for glass")
			}
			return err
		})
		if err != nil || !direct || m.scene.handle == 0 {
			t.Fatalf("glass pass %d direct=%v err=%v", i, direct, err)
		}
		if err := m.drain(); err != nil {
			t.Fatal(err)
		}
		mapped := unsafe.Slice((*byte)(objc.Send[unsafe.Pointer](m.output.handle, sel("contents"))), 96*64*4)
		copy(dst.Pix, mapped)
		compareMaterial(t, "CAMetalLayer", 1, dst, want)
		if i == 1 {
			d.Trim()
			if m.scene.handle != 0 || m.output.handle != 0 {
				t.Fatal("backdrop retained after Trim")
			}
		}
	}
}

func TestMetalInputSlotReuse(t *testing.T) {
	m := metal{next: 1}
	m.slots[0].input.size = 4096
	m.slots[1].input.size = 64
	if m.inputSlot(512) != 0 {
		t.Fatal("allocated an unnecessary buffer")
	}
	m.slots[0].command = 1
	m.slots[1].command = 2
	if m.inputSlot(512) != 2 {
		t.Fatal("waited despite free slot")
	}
	m.slots[2].command = 3
	if m.inputSlot(512) != m.next {
		t.Fatal("ring order lost")
	}
}
