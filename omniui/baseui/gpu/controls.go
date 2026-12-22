package gpu

import (
	_ "embed"
	"errors"
	"image"
	"math"
	"strings"
	"unsafe"

	"github.com/herlanai/omnigo/omniui/baseui/internal/paintcmd"
)

//go:embed controls.inc
var controlKernel string

//go:embed fragment.inc
var fragmentKernel string

//go:embed glass.inc
var glassKernel string

func kernel(source string) string {
	body := strings.Replace(controlKernel, "// FRAGMENT_KERNEL", fragmentKernel, 1)
	body = strings.Replace(body, "// GLASS_KERNEL", glassKernel, 1)
	return strings.Replace(source, "// CONTROL_KERNEL", body, 1)
}

// SupportsFragments reports support for baseui/shader command programs.
func (d *Device) SupportsFragments() bool {
	return d != nil && d.backend != nil && !d.closed
}

type backdropRenderer interface {
	renderBackdrop(*image.RGBA, []fill) error
}

// SupportsBackdrop reports whether two successive passes can share pixels
// without a host readback. Backdrop support is independent of presentation.
func (d *Device) SupportsBackdrop() bool {
	if !d.SupportsFragments() {
		return false
	}
	_, ok := d.backend.(backdropRenderer)
	return ok
}

// One tile header per 16x16 pixels. The shader visits only intersecting
// commands, in painter's order. Indices are exact integers in float32.
// Layout: frame | tile headers | command pairs | indices | path vertices | RGBA/alpha atlas.
const tileSize = 16
const maxRefs = 4_000_000

type tile struct{ next, count int }
type controlScratch struct {
	compact bool
	tiles   []tile
	regions []image.Rectangle
	data    []fill
}

// SupportsControlSize lets a surface select CPU painting for oversized frames.
func (d *Device) SupportsControlSize(w, h int) bool {
	return w >= 1 && h >= 1 && w <= 16384 && h <= 16384 && w*h <= 16_000_000
}

// DirectWindowActive reports whether a native target can accept the final
// pass without caller-allocated RGBA pixels. A failed presentation must
// materialize the fallback pixels in the supplied image.
func (d *Device) DirectWindowActive() bool {
	if d == nil || d.closed {
		return false
	}
	m, ok := d.backend.(interface{ directWindowActive() bool })
	return ok && m.directWindowActive()
}

// RenderControls implements baseui.Renderer. Data is consumed synchronously.
func (d *Device) RenderControls(dst *image.RGBA, frame paintcmd.Frame) error {
	if d == nil || d.closed || d.backend == nil {
		return errors.New("gpu: device closed")
	}
	if dst == nil {
		return errors.New("gpu: missing control target")
	}
	w, h := dst.Rect.Dx(), dst.Rect.Dy()
	if !d.SupportsControlSize(w, h) || dst.Rect.Min != (image.Point{}) || dst.Stride != 4*w || (len(dst.Pix) < 4*w*h && !(dst.Pix == nil && (frame.SaveBackdrop || (frame.Final && d.DirectWindowActive())))) {
		return errors.New("gpu: invalid control target or pixel budget exceeded")
	}
	if frame.Backdrop && d.backdrop != dst.Rect.Size() || frame.SaveBackdrop && (frame.Final || !d.SupportsBackdrop()) {
		return errors.New("gpu: missing or invalid backdrop pass")
	}
	d.backdrop = image.Point{}
	if frame.Final && !frame.Backdrop {
		if target, ok := d.backend.(interface {
			reuseFrame(image.Rectangle, paintcmd.Frame) (bool, error)
		}); ok {
			if reused, err := target.reuseFrame(dst.Rect, frame); reused || err != nil {
				d.failure = err
				return err
			}
		}
	}
	_, d.controls.compact = d.backend.(interface{ compactTileOffsets() })
	if frame.Final && !frame.Backdrop && len(frame.Commands) == 0 && len(frame.Atlas) == 0 && d.DirectWindowActive() {
		// The display kernel can broadcast the background directly. No tile
		// indices, command array or full-size output buffer are required.
		d.controls.regions = d.controls.regions[:0]
		d.controls.data = d.controls.data[:0]
	} else if err := d.controls.pack(w, h, frame); err != nil {
		return err
	}
	if frame.SaveBackdrop {
		d.failure = d.backend.(backdropRenderer).renderBackdrop(dst, d.controls.data)
		if d.failure == nil {
			d.backdrop = dst.Rect.Size()
		}
		return d.failure
	}
	if target, ok := d.backend.(interface {
		presentControls(*image.RGBA, *controlScratch, paintcmd.Frame) error
	}); ok && frame.Final {
		d.failure = target.presentControls(dst, &d.controls, frame)
	} else {
		d.failure = d.backend.render(dst, d.controls.data)
	}
	return d.failure
}

func (s *controlScratch) pack(w, h int, f paintcmd.Frame) error {
	if len(f.Commands) > paintcmd.MaxCommands || len(f.Atlas) > paintcmd.MaxAtlas {
		return errors.New("gpu: control frame budget exceeded")
	}
	cols, rows := (w+tileSize-1)/tileSize, (h+tileSize-1)/tileSize
	s.tiles = resize(s.tiles, cols*rows)
	s.regions = resize(s.regions, len(f.Commands))
	refs, vertices := 0, 0
	for i, c := range f.Commands {
		if c.Kind == paintcmd.Glass && !f.Backdrop {
			return errors.New("gpu: glass requires a backdrop")
		}
		r, err := region(c, w, h, len(f.Atlas))
		if err != nil {
			return err
		}
		s.regions[i] = r
		vertices += len(c.Vertices)
		if vertices > paintcmd.MaxVertices {
			return errors.New("gpu: path vertex budget exceeded")
		}
		refs += r.Dx() * r.Dy()
		if refs > maxRefs {
			return errors.New("gpu: control tile work budget exceeded")
		}
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				s.tiles[y*cols+x].count++
			}
		}
	}
	cmdStart := 1 + len(s.tiles)
	if s.compact {
		cmdStart = 1 + (len(s.tiles)+1+15)/16
	}
	indexStart := cmdStart + 2*len(f.Commands)
	vertexStart := indexStart + (refs+15)/16
	atlasStart := vertexStart + vertices
	n := atlasStart + (len(f.Atlas)+63)/64
	s.data = resize(s.data, n)
	data := s.data
	bg := f.Background
	data[0] = fill{Color: [4]float32{float32(bg.R), float32(bg.G), float32(bg.B), float32(bg.A)}, Style: [4]float32{1, float32(atlasStart)}}
	if f.Backdrop {
		data[0].Style[3] = 1
	}
	// Each tile starts at the preceding tile's end. The Metal kernel
	// consumes a dense prefix sum, including a leading zero.
	var offsets []float32
	if s.compact {
		data[0].Style[2] = float32(indexStart)
		offsets = unsafe.Slice((*float32)(unsafe.Pointer(&data[1])), len(s.tiles)+1)
	}
	cursor := 0
	for i, t := range s.tiles {
		if s.compact {
			offsets[i+1] = float32(cursor + t.count)
		} else {
			data[1+i].Bounds = [4]float32{float32(cursor), float32(cursor + t.count), float32(indexStart)}
		}
		s.tiles[i].next = cursor
		cursor += t.count
	}
	for i, c := range f.Commands {
		idx := cmdStart + 2*i
		col := c.Color
		if s.compact && c.Kind >= paintcmd.Shader {
			// The compact Metal path specializes ordinary frames to avoid
			// reserving a per-pixel shader stack on every screen.
			data[0].Style[0] = 2
		}
		data[idx] = fill{Bounds: c.Box, Color: [4]float32{float32(col.R), float32(col.G), float32(col.B), float32(col.A)}, Bottom: c.Clip, Style: [4]float32{float32(c.Kind), c.Width, c.Blur, float32(c.Offset / 4)}}
		data[idx+1] = fill{Bounds: c.Radii, Color: [4]float32{float32(c.Stride), float32(c.Rows)}}
		if c.Kind == paintcmd.MappedBitmap || c.Kind == paintcmd.Glass {
			a := c.Samples
			data[idx+1].Bottom = [4]float32{float32(a.Min.X), float32(a.Min.Y), float32(a.Dx()), float32(a.Dy())}
		}
		if len(c.Vertices) > 0 {
			data[idx+1].Color = [4]float32{float32(vertexStart), float32(len(c.Vertices)), c.Baseline}
			for _, v := range c.Vertices {
				data[vertexStart].Bounds = [4]float32{v[0], v[1]}
				vertexStart++
			}
		}
		r := s.regions[i]
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				t := &s.tiles[y*cols+x]
				at := t.next
				t.next++
				slot := &data[indexStart+at/16]
				vectors := [4]*[4]float32{&slot.Bounds, &slot.Color, &slot.Bottom, &slot.Style}
				vectors[(at/4)%4][at%4] = float32(idx)
			}
		}
	}
	if len(f.Atlas) > 0 {
		// fill contains only four contiguous float4 vectors. These bytes are
		// reinterpreted as uints by the kernel, never converted to floats.
		copy(unsafe.Slice((*byte)(unsafe.Pointer(&data[atlasStart])), len(f.Atlas)), f.Atlas)
	}
	return nil
}
func resize[T any](buf []T, n int) []T {
	if cap(buf) < n {
		// Leave room for small changes in a scrolling viewport.
		return make([]T, n, n+min(n/8, 2048))
	}
	buf = buf[:n]
	clear(buf)
	return buf
}

func region(c paintcmd.Command, w, h, size int) (image.Rectangle, error) {
	for _, vec := range [][4]float32{c.Box, c.Clip, c.Radii, {c.Width, c.Blur}} {
		for _, v := range vec {
			if !(v >= -1e9 && v <= 1e9) {
				return image.Rectangle{}, errors.New("gpu: invalid control geometry")
			}
		}
	}
	if c.Kind > paintcmd.Reflection {
		return image.Rectangle{}, errors.New("gpu: invalid command")
	}
	if c.Kind == paintcmd.Glass || c.Kind == paintcmd.Reflection {
		if c.Width <= 0 || c.Blur < 0 || c.Blur > 8 || c.Box[2] < c.Width || c.Box[3] < c.Width || c.Stride != w || c.Rows != h || len(c.Vertices) > 0 {
			return image.Rectangle{}, errors.New("gpu: invalid glass geometry")
		}
		if c.Offset < 0 || c.Offset > size || c.Offset%4 != 0 {
			return image.Rectangle{}, errors.New("gpu: invalid glass offset")
		}
		if a := c.Samples; a != (image.Rectangle{}) && (a.Empty() || !a.In(image.Rect(0, 0, w, h)) || (a.Dx()+a.Dy())*4 > size-c.Offset) {
			return image.Rectangle{}, errors.New("gpu: invalid glass samples")
		}
	} else if c.Kind == paintcmd.Shader {
		if c.Width <= 0 || c.Box[2] <= 0 || c.Box[3] <= 0 || !paintcmd.Fragment(c.Vertices).Valid() {
			return image.Rectangle{}, errors.New("gpu: invalid fragment program")
		}
	} else if c.Kind >= paintcmd.Polyline {
		if len(c.Vertices) < 2 || len(c.Vertices) > 4096 {
			return image.Rectangle{}, errors.New("gpu: invalid path size")
		}
	} else if c.Kind >= paintcmd.Bitmap {
		bytes := 1
		if c.Kind == paintcmd.MappedBitmap {
			r := c.Samples
			if r.Empty() || !r.In(image.Rect(0, 0, w, h)) || c.Offset < 0 || c.Offset > size || (r.Dx()+r.Dy())*4 > size-c.Offset {
				return image.Rectangle{}, errors.New("gpu: invalid bitmap samples")
			}
			size -= (r.Dx() + r.Dy()) * 4
		}
		if c.Kind != paintcmd.Glyph {
			bytes = 4
		}
		if c.Offset < 0 || c.Offset > size || c.Offset%4 != 0 || c.Stride <= 0 || c.Stride > 16384 || c.Rows <= 0 || c.Rows > 16384 || c.Stride*c.Rows*bytes > size-c.Offset {
			return image.Rectangle{}, errors.New("gpu: invalid control atlas")
		}
	}
	a, clip := c.Box, c.Clip
	x0, y0, x1, y1 := a[0], a[1], a[0]+a[2], a[1]+a[3]
	pad := float32(1)
	switch c.Kind {
	case paintcmd.Segment:
		x0, y0, x1, y1 = min(a[0], a[2]), min(a[1], a[3]), max(a[0], a[2]), max(a[1], a[3])
		pad += c.Width / 2
	case paintcmd.Shadow:
		pad += 3 * c.Blur
	}
	left, top := max(0, x0-pad, clip[0]), max(0, y0-pad, clip[1])
	right, bottom := min(float32(w), x1+pad, clip[2]), min(float32(h), y1+pad, clip[3])
	if right <= left || bottom <= top {
		return image.Rectangle{}, nil
	}
	return image.Rect(int(left)/tileSize, int(top)/tileSize, int(math.Ceil(float64(right)/tileSize)), int(math.Ceil(float64(bottom)/tileSize))), nil
}

// Accelerated reports whether the device has an active GPU backend.
func (d *Device) Accelerated() bool {
	if d == nil || d.closed || d.backend == nil {
		return false
	}
	b, ok := d.backend.(interface{ softwareOnly() bool })
	return !ok || !b.softwareOnly()
}

// ControlFailure distinguishes a failed native submission from application
// callback errors and invalid command budgets.
func (d *Device) ControlFailure() error { return d.failure }
