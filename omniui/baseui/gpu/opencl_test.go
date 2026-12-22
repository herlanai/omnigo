//go:build (windows || (linux && !android) || (darwin && !ios)) && (amd64 || arm64)

package gpu

import (
	"image/color"
	"os"
	"runtime"
	"testing"
)

func TestOpenCLNativePixels(t *testing.T) {
	kind := uint64(clGPU)
	switch os.Getenv("OMNIGO_TEST_OPENCL") {
	case "gpu":
	case "cpu":
		kind = 2 // Test-only OpenCL ICD, never selected by Open.
	default:
		t.Skip("set OMNIGO_TEST_OPENCL=gpu or cpu")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	backend, err := openCL(kind)
	if err != nil {
		t.Fatal(err)
	}
	d := &Device{backend: backend}
	defer d.Close()
	checkNativePixels(t, d)
}
func checkNativePixels(t *testing.T, d *Device) {
	t.Helper()
	checkMaterialPixels(t, d)
	checkControlPixels(t, d)
	checkPathPixels(t, d)
	frame, err := d.Render(32, 32, color.NRGBA{B: 255, A: 255}, []Rect{{X: 4, Y: 4, Width: 20, Height: 20, Color: color.NRGBA{R: 255, A: 255}}, {X: 12, Y: 12, Width: 40, Height: 40, Color: color.NRGBA{G: 255, A: 128}}})
	if err != nil {
		t.Fatal(err)
	}
	if got := frame.RGBAAt(0, 0); got != (color.RGBA{B: 255, A: 255}) {
		t.Fatal("background", got)
	}
	if got := frame.RGBAAt(5, 5); got != (color.RGBA{R: 255, A: 255}) {
		t.Fatal("rectangle", got)
	}
	if got := frame.RGBAAt(15, 15); got != (color.RGBA{R: 127, G: 128, A: 255}) {
		t.Fatal("blend", got)
	}
	if got := frame.RGBAAt(31, 31); got != (color.RGBA{G: 128, B: 127, A: 255}) {
		t.Fatal("clipped blend", got)
	}

	for _, width := range []int{3, 99, 1} {
		img, err := d.Render(width, 15, color.NRGBA{R: 255, A: 128}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if got := img.RGBAAt(width-1, 14); got != (color.RGBA{R: 128, A: 128}) {
			t.Fatalf("premultiplied background %v", got)
		}
	}
	bottom := color.NRGBA{B: 255, A: 255}
	rounded, err := d.RenderLayers(10, 10, color.NRGBA{}, []Layer{{Rect: Rect{Width: 10, Height: 10, Color: color.NRGBA{R: 255, A: 255}}, Radius: 5, Bottom: &bottom}})
	if err != nil {
		t.Fatal(err)
	}
	if rounded.RGBAAt(0, 0).A != 0 || rounded.RGBAAt(5, 1).R != 217 || rounded.RGBAAt(5, 8).B != 217 {
		t.Fatal("rounded gradient", rounded.RGBAAt(0, 0), rounded.RGBAAt(5, 1), rounded.RGBAAt(5, 8))
	}
	if alpha := rounded.RGBAAt(2, 0).A; alpha == 0 || alpha == 255 {
		t.Fatal("missing edge antialiasing", alpha)
	}
	if frame.RGBAAt(5, 5).R != 255 {
		t.Fatal("previously returned frame was overwritten")
	}
}
