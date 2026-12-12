//go:build windows && (amd64 || arm64)

package gpu

import (
	"image/color"
	"os"
	"testing"
)

func TestD3D11NativePixels(t *testing.T) {
	var d *Device
	switch os.Getenv("OMNIGO_TEST_D3D11") {
	case "gpu":
		var err error
		d, err = Open()
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := d.backend.(*d3dRenderer); !ok {
			d.Close()
			t.Fatal("Direct3D 11 unavailable, Open selected OpenCL")
		}
	case "warp":
		r, err := openD3D11(5) // D3D_DRIVER_TYPE_WARP, test only
		if err != nil {
			t.Fatal(err)
		}
		d = &Device{backend: r}
	default:
		t.Skip("set OMNIGO_TEST_D3D11=gpu or warp")
	}
	defer d.Close()
	checkNativePixels(t, d)

	// Keep the buffer sizes constant but change row stride, colors and
	// dispatch geometry. Each upload must replace the complete old batch.
	r := d.backend.(*d3dRenderer)
	input, output := r.input, r.output
	for _, width := range []int{10, 20, 5, 25} {
		height := 100 / width
		c := color.NRGBA{R: uint8(width), B: uint8(height), A: 255}
		frame, err := d.Render(width, height, color.NRGBA{}, []Rect{{
			X: float32(width - 1), Y: float32(height - 1), Width: 1, Height: 1, Color: c,
		}})
		if err != nil {
			t.Fatal(err)
		}
		if r.input != input || r.output != output {
			t.Fatal("equal-sized buffers were reallocated")
		}
		for y := range height {
			for x := range width {
				var want color.RGBA
				if x == width-1 && y == height-1 {
					want = color.RGBA(c)
				}
				if got := frame.RGBAAt(x, y); got != want {
					t.Fatalf("frame %dx%d, pixel (%d,%d): got %v, want %v", width, height, x, y, got, want)
				}
			}
		}
	}
}
