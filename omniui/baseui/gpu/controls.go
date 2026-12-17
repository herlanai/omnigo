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

func kernel(source string) string {
	return strings.Replace(source, "// CONTROL_KERNEL", controlKernel, 1)
}

// One tile header per 16x16 pixels. The shader visits only intersecting
// commands, in painter's order. Indices are exact integers in float32.
// Layout: frame | tile headers | command pairs | indices | path vertices | RGBA/alpha atlas.
const tileSize = 16
const maxRefs = 4_000_000

type tile struct{ next, count int }
type controlScratch struct {
	tiles   []tile
	regions []image.Rectangle
	data    []fill
}

// SupportsControlSize lets a surface select CPU painting for oversized frames.
func (d *Device) SupportsControlSize(w, h int) bool {
	return w >= 1 && h >= 1 && w <= 16384 && h <= 16384 && w*h <= 16_000_000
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
	if !d.SupportsControlSize(w, h) || dst.Rect.Min != (image.Point{}) || dst.Stride != 4*w || len(dst.Pix) < 4*w*h {
		return errors.New("gpu: invalid control target or pixel budget exceeded")
	}
	if err := d.controls.pack(w, h, frame); err != nil {
		return err
	}
	return d.backend.render(dst, d.controls.data)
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
	indexStart := cmdStart + 2*len(f.Commands)
	vertexStart := indexStart + (refs+15)/16
	atlasStart := vertexStart + vertices
	n := atlasStart + (len(f.Atlas)+63)/64
	s.data = resize(s.data, n)
	data := s.data
	bg := f.Background
	data[0] = fill{Color: [4]float32{float32(bg.R), float32(bg.G), float32(bg.B), float32(bg.A)}, Style: [4]float32{1, float32(atlasStart)}}
	cursor := 0
	for i, t := range s.tiles {
		data[1+i].Bounds = [4]float32{float32(cursor), float32(cursor + t.count), float32(indexStart)}
		s.tiles[i].next = cursor
		cursor += t.count
	}
	for i, c := range f.Commands {
		idx := cmdStart + 2*i
		col := c.Color
		data[idx] = fill{Bounds: c.Box, Color: [4]float32{float32(col.R), float32(col.G), float32(col.B), float32(col.A)}, Bottom: c.Clip, Style: [4]float32{float32(c.Kind), c.Width, c.Blur, float32(c.Offset / 4)}}
		data[idx+1] = fill{Bounds: c.Radii, Color: [4]float32{float32(c.Stride), float32(c.Rows)}}
		if c.Kind == paintcmd.MappedBitmap {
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
		return make([]T, n)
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
	if c.Kind > paintcmd.Polygon {
		return image.Rectangle{}, errors.New("gpu: invalid command")
	}
	if c.Kind >= paintcmd.Polyline {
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
