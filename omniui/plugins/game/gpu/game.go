// Package gamegpu renders instanced 3D meshes and ordered 2D atlas sprites
// into an opaque frame. Import it only in applications that opt into Metal.
package gamegpu

import (
	"errors"
	"image"
	"image/color"
	"math"
	"runtime"

	s "github.com/herlanai/omnigo/omniui/plugins/game/scene3d"
)

var ErrUnavailable = errors.New("gamegpu: Metal unavailable")

// Batch draws one uploaded mesh with each transform, in order.
type Batch struct {
	Mesh      int
	Instances []s.Transform
}

// Sprite uses a source rectangle in atlas coordinates, a center in screen
// pixels, positive pixel dimensions and a clockwise angle in radians.
type Sprite struct {
	Source                        image.Rectangle
	X, Y, Width, Height, Rotation float32
}

type Frame struct {
	Width, Height int
	Background    color.RGBA // Alpha ignored. Use opaque RGB values.
	Camera        s.Camera   // Required only for 3D.
	Batches       []Batch
	Sprites       []Sprite // Drawn over the 3D scene in submission order.
}

type vec [4]float32
type matrix [4]vec
type vertex struct{ Position, Color vec }
type quad struct{ Bounds, UV, Rotation vec }
type span struct{ first, count int }
type backend interface {
	render(*Renderer, Frame, matrix) error
	close()
}

// Renderer owns reusable resources. Use on one goroutine and close after use.
type Renderer struct {
	native     backend
	stream     []StreamVertex
	meshes     []span
	atlas      image.Rectangle
	transforms []matrix
	sprites    []quad
	output     *image.NRGBA
}

// Open snapshots static geometry and an optional atlas. Mesh indices match
// the input slice. Both resources may be shared by all subsequent frames.
func Open(meshes []*s.Mesh, atlas *image.NRGBA) (*Renderer, error) {
	return openRenderer(meshes, atlas, "")
}
func openRenderer(meshes []*s.Mesh, atlas *image.NRGBA, source string) (*Renderer, error) {
	if len(meshes) > 4096 {
		return nil, errors.New("gamegpu: too many meshes")
	}
	r := &Renderer{}
	var count int
	for _, m := range meshes {
		if m == nil || m.FaceCount() == 0 || m.FaceCount() > 1000000-count {
			return nil, errors.New("gamegpu: invalid mesh or triangle budget")
		}
		r.meshes = append(r.meshes, span{count * 3, m.FaceCount() * 3})
		count += m.FaceCount()
	}
	var pixels []byte
	if atlas != nil {
		b := atlas.Bounds()
		if b.Empty() || b.Dx() <= 0 || b.Dy() <= 0 || b.Dx() > 4096 || b.Dy() > 4096 || atlas.Stride < b.Dx()*4 || len(atlas.Pix) < b.Dx()*4 || (b.Dy()-1) > (len(atlas.Pix)-b.Dx()*4)/atlas.Stride {
			return nil, errors.New("gamegpu: invalid atlas")
		}
		r.atlas = b
		pixels = make([]byte, b.Dx()*b.Dy()*4)
		for y := range b.Dy() {
			copy(pixels[y*b.Dx()*4:(y+1)*b.Dx()*4], atlas.Pix[y*atlas.Stride:])
		}
	}
	vertices := make([]vertex, 0, 3*count)
	var scratch []s.Triangle
	for _, m := range meshes {
		scratch = m.AppendTo(scratch[:0], s.Identity())
		for _, t := range scratch {
			c := t.Color
			for _, p := range [3]s.Vec3{t.A, t.B, t.C} {
				v := vector(p, 1)
				if !valid(v) {
					return nil, errors.New("gamegpu: vertex exceeds float32 range")
				}
				vertices = append(vertices, vertex{v, vec{float32(c.R) / 255, float32(c.G) / 255, float32(c.B) / 255, 1}})
			}
		}
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	n, err := open(vertices, pixels, r.atlas, source)
	if err != nil {
		return nil, err
	}
	r.native = n
	return r, nil
}
func vector(v s.Vec3, w float32) vec { return vec{float32(v.X), float32(v.Y), float32(v.Z), w} }
func valid(v vec) bool {
	for _, x := range v {
		if !(x >= -math.MaxFloat32 && x <= math.MaxFloat32) {
			return false
		}
	}
	return true
}
func (r *Renderer) prepare(f Frame) (matrix, error) {
	var cam matrix
	if f.Width < 1 || f.Height < 1 || f.Width > 4096 || f.Height > 4096 || f.Width*f.Height > 9000000 || len(f.Sprites) > 100000 || len(f.Batches) > 4096 {
		return cam, errors.New("gamegpu: frame budget exceeded")
	}
	r.transforms = r.transforms[:0]
	r.sprites = r.sprites[:0]
	remaining := 4000000
	for _, b := range f.Batches {
		if b.Mesh < 0 || b.Mesh >= len(r.meshes) || len(b.Instances) > 100000-len(r.transforms) || len(b.Instances) > remaining/(r.meshes[b.Mesh].count/3) {
			return cam, errors.New("gamegpu: invalid batch or instance budget")
		}
		remaining -= len(b.Instances) * (r.meshes[b.Mesh].count / 3)
		for _, t := range b.Instances {
			m := matrix{vector(t.X, 0), vector(t.Y, 0), vector(t.Z, 0), vector(t.Origin, 1)}
			for _, v := range m {
				if !valid(v) {
					return cam, errors.New("gamegpu: invalid transform")
				}
			}
			r.transforms = append(r.transforms, m)
		}
	}
	if len(r.transforms) > 0 || len(r.stream) > 0 {
		c := f.Camera
		x, y, z, t, err := c.Basis()
		if err != nil {
			return cam, err
		}
		a := c.Far / (c.Far - c.Near)
		cam = matrix{vector(x.Scale(float64(f.Height)/float64(f.Width)/t), 0), vector(y.Scale(1/t), 0), vector(z, float32(a)), vector(c.Position, float32(-c.Near*a))}
		for _, v := range cam {
			if !valid(v) {
				return cam, errors.New("gamegpu: camera exceeds float32 range")
			}
		}
	}
	for _, q := range f.Sprites {
		b := q.Source
		bounds := vec{q.X, q.Y, q.Width, q.Height}
		if b.Empty() || !b.In(r.atlas) || !valid(bounds) || q.Width <= 0 || q.Height <= 0 || !valid(vec{q.Rotation}) {
			return cam, errors.New("gamegpu: invalid sprite")
		}
		b = b.Sub(r.atlas.Min)
		sn, cs := math.Sincos(float64(q.Rotation))
		r.sprites = append(r.sprites, quad{bounds, vec{float32(b.Min.X), float32(b.Min.Y), float32(b.Dx()), float32(b.Dy())}, vec{float32(sn), float32(cs)}})
	}
	return cam, nil
}

// Render waits for GPU completion and returns pixels valid until the next call.
func (r *Renderer) Render(f Frame) (*image.NRGBA, error) {
	if r.native == nil {
		return nil, errors.New("gamegpu: closed renderer")
	}
	cam, err := r.prepare(f)
	if err != nil {
		return nil, err
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err = r.native.render(r, f, cam); err != nil {
		return nil, err
	}
	return r.output, nil
}

func (r *Renderer) Close() {
	if r.native != nil {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		r.native.close()
		*r = Renderer{}
	}
}
