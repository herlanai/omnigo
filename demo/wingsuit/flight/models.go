package flight

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"sync"

	gpu "github.com/herlanai/omnigo/omniui/plugins/game/gpu"
)

//go:embed models/flight.mesh.gz
var assets []byte

// Material numbers are shared by the Blender exporter and valley.metal.
const (
	solid = iota
	fabric
	helmet
	glass
	limestone
	pine
	meadow
	river
	atmosphere
	canopy
)

type point struct{ p, n vec }
type face struct {
	indices [3]uint32
	rgba    [4]byte
}
type model struct {
	points []point
	faces  []face
}
type library struct{ pilot, bridge, spire model }

func readModels(data []byte) (library, error) {
	var lib library
	z, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return lib, err
	}
	defer z.Close()
	var magic [4]byte
	if _, err = io.ReadFull(z, magic[:]); err != nil || string(magic[:]) != "SKY1" {
		return lib, errors.New("flight: invalid model header")
	}
	for _, m := range []*model{&lib.pilot, &lib.bridge, &lib.spire} {
		var counts [2]uint32
		if err = binary.Read(z, binary.LittleEndian, &counts); err != nil {
			return lib, err
		}
		if counts[0] == 0 || counts[0] > 50000 || counts[1] == 0 || counts[1] > 50000 {
			return lib, errors.New("flight: invalid mesh size")
		}
		m.points = make([]point, counts[0])
		for i := range m.points {
			var a [6]float32
			if err = binary.Read(z, binary.LittleEndian, &a); err != nil {
				return lib, err
			}
			// Blender Z-up to game Y-up.
			m.points[i] = point{v(float64(a[0]), float64(a[2]), -float64(a[1])), v(float64(a[3]), float64(a[5]), -float64(a[4]))}
		}
		m.faces = make([]face, counts[1])
		for i := range m.faces {
			f := &m.faces[i]
			if err = binary.Read(z, binary.LittleEndian, &f.indices); err != nil {
				return lib, err
			}
			if _, err = io.ReadFull(z, f.rgba[:]); err != nil {
				return lib, err
			}
			if max(f.indices[0], f.indices[1], f.indices[2]) >= counts[0] {
				return lib, errors.New("flight: invalid mesh indices")
			}
		}
	}
	var tail [1]byte
	if _, err = z.Read(tail[:]); err != io.EOF {
		return lib, errors.New("flight: invalid model trailer")
	}
	return lib, nil
}

// Immutable bundled assets, shared across game sessions.
var models = sync.OnceValue(func() library {
	data, err := readModels(assets)
	if err != nil {
		panic(err)
	}
	return data
})

type float4 = [4]float32
type mesh []gpu.StreamVertex

func vector(p vec, w float32) float4 { return float4{float32(p.X), float32(p.Y), float32(p.Z), w} }
func color4(c tint) float4 {
	return float4{float32(c.R) / 255, float32(c.G) / 255, float32(c.B) / 255, 1}
}
func (m *mesh) vertex(p vec, tag float32, c, data float4) {
	*m = append(*m, gpu.StreamVertex{Position: vector(p, tag), Color: c, Data: data})
}
func (m *mesh) panel(a, b, c, d vec, col tint, tag float32) {
	n := vector(unit(b.Sub(a).Cross(c.Sub(a))), 0)
	for _, p := range [...]vec{a, b, c, a, c, d} {
		m.vertex(p, tag, color4(col), n)
	}
}
func (m *mesh) quad(a, b, c, d vec, col tint) { m.panel(a, b, c, d, col, solid) }
func (m *mesh) tri(a, b, c vec, col tint) {
	for _, p := range [...]vec{a, b, c} {
		m.vertex(p, solid, color4(col), float4{})
	}
}

type basis struct{ x, y, z vec }

func (b basis) apply(p vec) vec { return b.x.Scale(p.X).Add(b.y.Scale(p.Y)).Add(b.z.Scale(p.Z)) }
func unit(p vec) vec            { return p.Scale(1 / math.Sqrt(max(1e-20, p.Dot(p)))) }

// Transform indexed vertices once per instance, including the inverse
// transpose for non-uniformly scaled rock faces.
func (m *mesh) addModel(src model, origin vec, b basis, scale vec, scratch []point) {
	transformed := scratch
	if len(scratch) < len(src.points) {
		transformed = make([]point, len(src.points))
	}
	for i, t := range src.points {
		p, n := t.p, t.n
		p = b.apply(v(p.X*scale.X, p.Y*scale.Y, p.Z*scale.Z))
		n = unit(b.apply(v(n.X/scale.X, n.Y/scale.Y, n.Z/scale.Z)))
		transformed[i] = point{origin.Add(p), n}
	}
	for _, f := range src.faces {
		col := color4(tint{R: f.rgba[0], G: f.rgba[1], B: f.rgba[2]})
		for _, i := range f.indices {
			t := transformed[i]
			m.vertex(t.p, float32(f.rgba[3]), col, vector(t.n, 0))
		}
	}
}
