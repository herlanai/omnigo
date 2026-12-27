package scene3d

import (
	"errors"
	"image/color"
	"math"
)

var errPrimitive = errors.New("scene3d: invalid primitive dimensions or segment count")

// Cylinder builds a capped cylinder centered on the origin along the Y axis.
// Segments is the number of edges around a cap (3 to 4096).
func Cylinder(radius, height float64, segments int, tint color.NRGBA) (*Mesh, error) {
	return roundSolid(radius, height, segments, tint, false)
}

// Cone builds a capped cone from Y=-height/2 to an apex at Y=height/2.
// Segments is the number of edges around the base (3 to 4096).
func Cone(radius, height float64, segments int, tint color.NRGBA) (*Mesh, error) {
	return roundSolid(radius, height, segments, tint, true)
}

func roundSolid(radius, height float64, segments int, tint color.NRGBA, cone bool) (*Mesh, error) {
	if !finite(radius) || !finite(height) || radius <= 0 || height/2 <= 0 || segments < 3 || segments > 4096 {
		return nil, errPrimitive
	}
	// Both solids share one bottom ring. Index 1 is the top center or apex.
	rings := 2
	if cone {
		rings = 1
	}
	m := &Mesh{vertices: make([]Vec3, 2+segments*rings), faces: make([]Face, 0, 2*segments*rings)}
	m.vertices[0].Y, m.vertices[1].Y = -height/2, height/2
	for i := range segments {
		s, c := math.Sincos(float64(i) * 2 * math.Pi / float64(segments))
		a, b := 2+i, 2+(i+1)%segments
		m.vertices[a] = Vec3{radius * c, -height / 2, radius * s}
		m.faces = append(m.faces, Face{[3]int{0, a, b}, tint})
		if cone {
			m.faces = append(m.faces, Face{[3]int{a, 1, b}, tint})
			continue
		}
		u, v := a+segments, b+segments
		m.vertices[u] = Vec3{radius * c, height / 2, radius * s}
		m.faces = append(m.faces, Face{[3]int{1, v, u}, tint}, Face{[3]int{a, u, b}, tint}, Face{[3]int{b, u, v}, tint})
	}
	return m, nil
}

// Torus builds a horizontal ring centered at the origin. Radius measures
// to the centerline of the tube. Its cross-section has radius tube < radius.
// Both counts are 3 to 4096, with a combined limit of 500,000 vertices.
func Torus(radius, tube float64, segments, sides int, tint color.NRGBA) (*Mesh, error) {
	if !finite(radius+tube) || tube <= 0 || radius <= tube || segments < 3 || segments > 4096 || sides < 3 || sides > 4096 || segments*sides > 500000 {
		return nil, errPrimitive
	}
	n := segments * sides
	m := &Mesh{vertices: make([]Vec3, n), faces: make([]Face, 0, 2*n)}
	for j := range sides {
		s, c := math.Sincos(float64(j) * 2 * math.Pi / float64(sides))
		m.vertices[j] = Vec3{X: radius + tube*c, Y: tube * s}
	}
	for i := range segments {
		s, c := math.Sincos(float64(i) * 2 * math.Pi / float64(segments))
		row, next := i*sides, (i+1)%segments*sides
		for j := range sides {
			k := (j + 1) % sides
			v := m.vertices[j]
			m.vertices[row+j] = Vec3{v.X * c, v.Y, v.X * s}
			m.faces = append(m.faces, Face{[3]int{row + j, row + k, next + j}, tint}, Face{[3]int{next + j, row + k, next + k}, tint})
		}
	}
	return m, nil
}
