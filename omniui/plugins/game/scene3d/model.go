package scene3d

import (
	"errors"
	"image/color"
	"math"
)

// Transform is an affine frame, represented by three basis vectors and an origin.
type Transform struct{ X, Y, Z, Origin Vec3 }

func Identity() Transform { return Transform{X: Vec3{X: 1}, Y: Vec3{Y: 1}, Z: Vec3{Z: 1}} }
func RotationY(angle float64) Transform {
	s, c := math.Sincos(angle)
	return Transform{X: Vec3{X: c, Z: -s}, Y: Vec3{Y: 1}, Z: Vec3{X: s, Z: c}}
}
func (t Transform) direction(p Vec3) Vec3 {
	return t.X.Scale(p.X).Add(t.Y.Scale(p.Y)).Add(t.Z.Scale(p.Z))
}
func (t Transform) Apply(p Vec3) Vec3 { return t.Origin.Add(t.direction(p)) }
func (t Transform) Compose(child Transform) Transform {
	return Transform{t.direction(child.X), t.direction(child.Y), t.direction(child.Z), t.Apply(child.Origin)}
}

type Face struct {
	Vertices [3]int
	Color    color.NRGBA
}
type Mesh struct {
	vertices []Vec3
	faces    []Face
}

// NewMesh copies indexed geometry so instances can safely share it.
func NewMesh(vertices []Vec3, faces []Face) (*Mesh, error) {
	for _, v := range vertices {
		if !valid(v) {
			return nil, errors.New("scene3d: nonfinite mesh vertex")
		}
	}
	for _, f := range faces {
		for _, i := range f.Vertices {
			if i < 0 || i >= len(vertices) {
				return nil, errors.New("scene3d: mesh index out of bounds")
			}
		}
	}
	return &Mesh{append([]Vec3(nil), vertices...), append([]Face(nil), faces...)}, nil
}

// AppendTo emits an instance into a caller-owned render list.
func (m *Mesh) AppendTo(dst []Triangle, t Transform) []Triangle {
	for _, f := range m.faces {
		i := f.Vertices
		dst = append(dst, Triangle{t.Apply(m.vertices[i[0]]), t.Apply(m.vertices[i[1]]), t.Apply(m.vertices[i[2]]), f.Color})
	}
	return dst
}

// Bounds is an axis-aligned volume. Overlaps requires positive intersection on all axes.
type Bounds struct{ Min, Max Vec3 }

func (a Bounds) Overlaps(b Bounds) bool {
	return math.Max(a.Min.X, b.Min.X) < math.Min(a.Max.X, b.Max.X) &&
		math.Max(a.Min.Y, b.Min.Y) < math.Min(a.Max.Y, b.Max.Y) &&
		math.Max(a.Min.Z, b.Min.Z) < math.Min(a.Max.Z, b.Max.Z)
}

// Transformed encloses all eight transformed corners of an ordered box.
func (a Bounds) Transformed(t Transform) Bounds {
	c := t.Apply(a.Min.Add(a.Max).Scale(.5))
	h := a.Max.Sub(a.Min).Scale(.5)
	e := Vec3{math.Abs(t.X.X)*h.X + math.Abs(t.Y.X)*h.Y + math.Abs(t.Z.X)*h.Z,
		math.Abs(t.X.Y)*h.X + math.Abs(t.Y.Y)*h.Y + math.Abs(t.Z.Y)*h.Z,
		math.Abs(t.X.Z)*h.X + math.Abs(t.Y.Z)*h.Y + math.Abs(t.Z.Z)*h.Z}
	return Bounds{c.Sub(e), c.Add(e)}
}

// FaceCount returns the number of triangles in a mesh.
func (m *Mesh) FaceCount() int { return len(m.faces) }

// Bounds returns the local axis-aligned extent of the mesh vertices.
func (m *Mesh) Bounds() (Bounds, bool) {
	if m == nil || len(m.vertices) == 0 {
		return Bounds{}, false
	}
	lo, hi := m.vertices[0], m.vertices[0]
	for _, p := range m.vertices[1:] {
		lo = Vec3{min(p.X, lo.X), min(p.Y, lo.Y), min(p.Z, lo.Z)}
		hi = Vec3{max(p.X, hi.X), max(p.Y, hi.Y), max(p.Z, hi.Z)}
	}
	return Bounds{lo, hi}, true
}
