// Package gpu is a native GPU renderer. It is not imported by baseui.
package gpu

import (
	"errors"
	"image"
	"image/color"
	"math"
)

var ErrUnavailable = errors.New("gpu: native GPU backend unavailable")

type Rect struct {
	X, Y, Width, Height float32
	Color               color.NRGBA
}

// Layer draws a rectangle with optional rounded corners and a vertical
// gradient. Radius is in pixels. A nil Bottom uses the same color throughout.
type Layer struct {
	Rect
	Radius float32
	Bottom *color.NRGBA
}

type renderer interface {
	render(*image.RGBA, []fill) error
	close()
}

// Device is confined to its owning UI goroutine. Close releases native resources.
type Device struct {
	backdrop image.Point
	backend  renderer
	closed   bool
	fills    []fill
	controls controlScratch
	failure  error
}

func Open() (*Device, error) {
	b, err := openRenderer()
	if err != nil {
		return nil, err
	}
	return &Device{backend: b}, nil
}

// Render batches ordered, alpha-composited axis-aligned rectangle fills on the
// GPU. Pixel centers determine coverage, preserving the hard edges of Rect.
func (d *Device) Render(width, height int, background color.NRGBA, rects []Rect) (*image.RGBA, error) {
	return d.render(width, height, background, rects, nil)
}

// RenderLayers composites rounded, antialiased fills and vertical gradients.
// Gradient colors are interpolated in premultiplied RGBA. Returned frames
// remain independent of this device and subsequent renders.
func (d *Device) RenderLayers(width, height int, background color.NRGBA, layers []Layer) (*image.RGBA, error) {
	return d.render(width, height, background, nil, layers)
}

func (d *Device) render(width, height int, background color.NRGBA, rects []Rect, layers []Layer) (*image.RGBA, error) {
	n := len(rects) + len(layers)
	if d.closed {
		return nil, errors.New("gpu: device closed")
	}
	if width <= 0 || height <= 0 || width > 16384 || height > 16384 || int64(width)*int64(height) > 16_000_000 || n > 4096 || int64(width)*int64(height)*int64(max(1, n)) > 64_000_000 {
		return nil, errors.New("gpu: frame work budget exceeded")
	}
	if cap(d.fills) < n+1 {
		d.fills = make([]fill, n+1)
	}
	d.fills = d.fills[:n+1]
	d.fills[0] = fill{Color: rgba(background)}
	for i := 0; i < n; i++ {
		var layer Layer
		if layers != nil {
			layer = layers[i]
		} else {
			layer.Rect = rects[i]
		}
		r := layer.Rect
		for _, v := range []float32{r.X, r.Y, r.Width, r.Height, layer.Radius} {
			if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
				return nil, errors.New("gpu: non-finite geometry")
			}
		}
		if r.Width < 0 || r.Height < 0 {
			return nil, errors.New("gpu: negative rectangle size")
		}
		if layer.Radius < 0 {
			return nil, errors.New("gpu: negative radius")
		}
		f := fill{Bounds: [4]float32{r.X, r.Y, r.Width, r.Height}, Color: rgba(r.Color)}
		f.Bottom = f.Color
		if layer.Bottom != nil {
			f.Bottom = rgba(*layer.Bottom)
		}
		f.Style[0] = min(layer.Radius, min(r.Width, r.Height)/2)
		d.fills[i+1] = f
	}
	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	if err := d.backend.render(dst, d.fills); err != nil {
		return nil, err
	}
	return dst, nil
}
func (d *Device) Close() {
	if !d.closed {
		d.closed = true
		d.backend.close()
		d.fills = nil
		d.controls = controlScratch{}
	}
}

// Four float4 vectors, laid out identically in Metal, Direct3D and OpenCL.
type fill struct{ Bounds, Color, Bottom, Style [4]float32 }

func rgba(c color.NRGBA) [4]float32 {
	return [4]float32{float32(c.R) / 255, float32(c.G) / 255, float32(c.B) / 255, float32(c.A) / 255}
}

// Trim releases reusable buffers while preserving the compiled pipeline.
// Call on the owning UI goroutine between frames.
func (d *Device) Trim() {
	if d == nil || d.closed {
		return
	}
	if b, ok := d.backend.(interface{ trim() }); ok {
		b.trim()
	}
	d.controls = controlScratch{}
	d.fills = nil
	d.backdrop = image.Point{}
}
