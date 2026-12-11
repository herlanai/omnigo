// Package gltf imports the default static triangle scene of a glTF 2.0 or GLB
// asset into a shared OmniGo mesh. Nodes are baked into world-space vertices.
package gltf

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"image/color"
	"io"
	"io/fs"
	"math"
	"net/url"
	"path"
	"strings"

	s "github.com/herlanai/omnigo/omniui/plugins/game/scene3d"
)

const maxBytes = 64 << 20

var le = binary.LittleEndian

type node struct {
	Mesh, Skin                           *int
	Children                             []int
	Matrix, Translation, Scale, Rotation []float64
}
type primitive struct {
	Attributes              map[string]int
	Indices, Material, Mode *int
	Targets                 []json.RawMessage
}
type document struct {
	Asset              struct{ Version string }
	ExtensionsRequired []string
	Scene              *int
	Scenes             []struct{ Nodes []int }
	Nodes              []node
	Meshes             []struct{ Primitives []primitive }
	Materials          []struct {
		PBRMetallicRoughness struct{ BaseColorFactor []float64 }
	}
	Buffers []struct {
		URI        string
		ByteLength int
	}
	BufferViews []struct{ Buffer, ByteOffset, ByteLength, ByteStride int }
	Accessors   []struct {
		BufferView                       *int
		ByteOffset, Count, ComponentType int
		Type                             string
		Sparse                           json.RawMessage
		Normalized                       bool
	}
}
type loader struct {
	document
	data     [][]byte
	seen     []bool
	vertices []s.Vec3
	faces    []s.Face
}

func read(root fs.FS, name string, limit int) ([]byte, error) {
	if root == nil || !fs.ValidPath(name) {
		return nil, errors.New("gltf: invalid file path")
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, int64(limit)+1))
	if len(b) > limit {
		return nil, errors.New("gltf: file budget exceeded")
	}
	return b, err
}

// Load reads a file and relative .bin resources from a trusted asset FS.
// URI schemes and parent traversal are disallowed. Use embed.FS for bundled assets.
func Load(root fs.FS, name string) (*s.Mesh, error) {
	b, err := read(root, name, maxBytes)
	if err != nil {
		return nil, err
	}
	return decode(b, root, path.Dir(name))
}

// Decode accepts self-contained GLB or JSON with base64 data buffers.
func Decode(data []byte) (*s.Mesh, error) { return decode(data, nil, ".") }

func unpack(b []byte) ([]byte, []byte, error) {
	if !bytes.HasPrefix(b, []byte("glTF")) {
		return b, nil, nil
	}
	if len(b) < 20 || le.Uint32(b[4:]) != 2 || int(le.Uint32(b[8:])) != len(b) {
		return nil, nil, errors.New("gltf: invalid GLB header")
	}
	var doc, bin []byte
	for b = b[12:]; len(b) > 0; {
		if len(b) < 8 {
			return nil, nil, errors.New("gltf: short chunk")
		}
		n, kind := int(le.Uint32(b)), le.Uint32(b[4:])
		b = b[8:]
		if n < 0 || n%4 != 0 || n > len(b) {
			return nil, nil, errors.New("gltf: invalid chunk size")
		}
		if doc == nil && kind != 0x4e4f534a {
			return nil, nil, errors.New("gltf: expected JSON chunk")
		}
		switch kind {
		case 0x4e4f534a:
			if doc != nil {
				return nil, nil, errors.New("gltf: duplicate JSON")
			}
			doc = b[:n]
		case 0x004e4942:
			if bin != nil {
				return nil, nil, errors.New("gltf: duplicate BIN")
			}
			bin = b[:n]
		}
		b = b[n:]
	}
	return doc, bin, nil
}
func decode(b []byte, root fs.FS, dir string) (*s.Mesh, error) {
	if len(b) > maxBytes {
		return nil, errors.New("gltf: asset too large")
	}
	raw, bin, err := unpack(b)
	if err != nil {
		return nil, err
	}
	var l loader
	if err = json.Unmarshal(raw, &l.document); err != nil {
		return nil, fmt.Errorf("gltf: %w", err)
	}
	if l.Asset.Version != "2.0" || len(l.ExtensionsRequired) > 0 {
		return nil, errors.New("gltf: expected version 2.0 without required extensions")
	}
	remaining := maxBytes
	for i, buf := range l.Buffers {
		if buf.ByteLength <= 0 || buf.ByteLength > remaining {
			return nil, errors.New("gltf: invalid buffer size")
		}
		remaining -= buf.ByteLength
		var data []byte
		switch {
		case buf.URI == "" && i == 0 && bin != nil:
			if len(bin)-buf.ByteLength > 3 {
				return nil, errors.New("gltf: excess BIN padding")
			}
			data = bin
		case strings.HasPrefix(buf.URI, "data:application/octet-stream;base64,") || strings.HasPrefix(buf.URI, "data:application/gltf-buffer;base64,"):
			_, body, _ := strings.Cut(buf.URI, ",")
			data, err = base64.StdEncoding.DecodeString(body)
		default:
			name, e := url.PathUnescape(buf.URI)
			if e != nil || root == nil || name == "" || !fs.ValidPath(name) || strings.ContainsAny(name, ":\\?#") {
				return nil, errors.New("gltf: expected relative buffer path")
			}
			// A companion file may contain padding beyond the declared buffer.
			f, openErr := root.Open(path.Join(dir, name))
			if openErr != nil {
				return nil, fmt.Errorf("gltf: buffer %d: %w", i, openErr)
			}
			data, err = io.ReadAll(io.LimitReader(f, int64(buf.ByteLength)))
			f.Close()
		}
		if err != nil {
			return nil, fmt.Errorf("gltf: buffer %d: %w", i, err)
		}
		if len(data) < buf.ByteLength {
			return nil, errors.New("gltf: truncated buffer")
		}
		l.data = append(l.data, data[:buf.ByteLength])
	}
	scene := 0
	if l.Scene != nil {
		scene = *l.Scene
	}
	if scene < 0 || scene >= len(l.Scenes) {
		return nil, errors.New("gltf: no valid scene")
	}
	l.seen = make([]bool, len(l.Nodes))
	for _, idx := range l.Scenes[scene].Nodes {
		if err := l.visit(idx, s.Identity(), 0); err != nil {
			return nil, err
		}
	}
	if len(l.faces) == 0 {
		return nil, errors.New("gltf: scene has no triangles")
	}
	return s.NewMesh(l.vertices, l.faces)
}

func (n node) transform() (s.Transform, error) {
	bad := errors.New("gltf: invalid node transform")
	t := s.Identity()
	if m := n.Matrix; m != nil {
		if len(m) != 16 || n.Scale != nil || n.Translation != nil || n.Rotation != nil || m[3] != 0 || m[7] != 0 || m[11] != 0 || m[15] != 1 {
			return t, bad
		}
		return s.Transform{X: s.Vec3{X: m[0], Y: m[1], Z: m[2]}, Y: s.Vec3{X: m[4], Y: m[5], Z: m[6]}, Z: s.Vec3{X: m[8], Y: m[9], Z: m[10]}, Origin: s.Vec3{X: m[12], Y: m[13], Z: m[14]}}, nil
	}
	if p := n.Translation; p != nil {
		if len(p) != 3 {
			return t, bad
		}
		t.Origin = s.Vec3{X: p[0], Y: p[1], Z: p[2]}
	}
	if q := n.Rotation; q != nil {
		if len(q) != 4 {
			return t, bad
		}
		v := s.Vec3{X: q[0], Y: q[1], Z: q[2]}
		if math.Abs(v.Dot(v)+q[3]*q[3]-1) > .001 {
			return t, bad
		}
		rotate := func(p s.Vec3) s.Vec3 { return p.Add(v.Cross(p).Scale(2 * q[3])).Add(v.Cross(v.Cross(p)).Scale(2)) }
		t.X, t.Y, t.Z = rotate(t.X), rotate(t.Y), rotate(t.Z)
	}
	if p := n.Scale; p != nil {
		if len(p) != 3 {
			return t, bad
		}
		t.X = t.X.Scale(p[0])
		t.Y = t.Y.Scale(p[1])
		t.Z = t.Z.Scale(p[2])
	}
	return t, nil
}
func (l *loader) visit(i int, parent s.Transform, depth int) error {
	if depth > 128 || i < 0 || i >= len(l.Nodes) || l.seen[i] {
		return errors.New("gltf: invalid or repeated scene node")
	}
	l.seen[i] = true
	n := l.Nodes[i]
	if n.Skin != nil {
		return errors.New("gltf: skins unsupported")
	}
	local, err := n.transform()
	if err != nil {
		return err
	}
	t := parent.Compose(local)
	if n.Mesh != nil {
		m := *n.Mesh
		if m < 0 || m >= len(l.Meshes) {
			return errors.New("gltf: missing mesh")
		}
		for j, p := range l.Meshes[m].Primitives {
			if err := l.add(p, t); err != nil {
				return fmt.Errorf("gltf: mesh %d primitive %d: %w", m, j, err)
			}
		}
	}
	for _, child := range n.Children {
		if err := l.visit(child, t, depth+1); err != nil {
			return err
		}
	}
	return nil
}

type stream struct {
	b                   []byte
	count, stride, size int
}

func (l *loader) stream(i int, position bool) (stream, error) {
	bad := errors.New("invalid or unsupported accessor")
	if i < 0 || i >= len(l.Accessors) {
		return stream{}, bad
	}
	a := l.Accessors[i]
	if a.BufferView == nil || *a.BufferView < 0 || *a.BufferView >= len(l.BufferViews) || a.Count <= 0 || a.Normalized || a.Sparse != nil {
		return stream{}, bad
	}
	v := l.BufferViews[*a.BufferView]
	if v.Buffer < 0 || v.Buffer >= len(l.data) {
		return stream{}, bad
	}
	data := l.data[v.Buffer]
	if v.ByteOffset < 0 || v.ByteLength <= 0 || v.ByteOffset > len(data)-v.ByteLength {
		return stream{}, bad
	}
	size := 12
	if position {
		if a.Type != "VEC3" || a.ComponentType != 5126 {
			return stream{}, bad
		}
	} else {
		if a.Type != "SCALAR" {
			return stream{}, bad
		}
		switch a.ComponentType {
		case 5121:
			size = 1
		case 5123:
			size = 2
		case 5125:
			size = 4
		default:
			return stream{}, bad
		}
	}
	stride := v.ByteStride
	if stride == 0 {
		stride = size
	} else if stride < size || stride > 252 || stride%4 != 0 {
		return stream{}, bad
	}
	if a.ByteOffset < 0 || a.ByteOffset > v.ByteLength-size || a.Count-1 > (v.ByteLength-size-a.ByteOffset)/stride {
		return stream{}, bad
	}
	return stream{data[v.ByteOffset+a.ByteOffset : v.ByteOffset+v.ByteLength], a.Count, stride, size}, nil
}
func (l *loader) add(p primitive, t s.Transform) error {
	idx, ok := p.Attributes["POSITION"]
	if !ok || p.Mode != nil && *p.Mode != 4 || len(p.Targets) > 0 {
		return errors.New("expected static triangles with POSITION")
	}
	pos, err := l.stream(idx, true)
	if err != nil {
		return err
	}
	count := pos.count
	var indices stream
	if p.Indices != nil {
		indices, err = l.stream(*p.Indices, false)
		if err != nil {
			return err
		}
		count = indices.count
	}
	base := len(l.vertices)
	if count%3 != 0 || count/3 > 1000000-len(l.faces) || pos.count > 3000000-base {
		return errors.New("invalid triangle count or geometry budget exceeded")
	}
	tint := color.NRGBA{R: 213, G: 222, B: 236, A: 255}
	if p.Material != nil {
		m := *p.Material
		if m < 0 || m >= len(l.Materials) {
			return errors.New("invalid material")
		}
		if c := l.Materials[m].PBRMetallicRoughness.BaseColorFactor; c != nil {
			if len(c) != 4 {
				return errors.New("invalid baseColorFactor")
			}
			for _, x := range c {
				if x < 0 || x > 1 {
					return errors.New("invalid color")
				}
			}
			srgb := func(x float64) uint8 {
				if x <= .0031308 {
					return uint8(255*12.92*x + .5)
				}
				return uint8(255*(1.055*math.Pow(x, 1/2.4)-.055) + .5)
			}
			tint = color.NRGBA{R: srgb(c[0]), G: srgb(c[1]), B: srgb(c[2]), A: 255}
		}
	}
	f32 := func(b []byte) float64 { return float64(math.Float32frombits(le.Uint32(b))) }
	for i := range pos.count {
		b := pos.b[i*pos.stride:]
		l.vertices = append(l.vertices, t.Apply(s.Vec3{X: f32(b), Y: f32(b[4:]), Z: f32(b[8:])}))
	}
	for i := 0; i < count; i += 3 {
		face := s.Face{Color: tint}
		for j := range 3 {
			k := i + j
			if p.Indices != nil {
				b := indices.b[k*indices.stride:]
				switch indices.size {
				case 1:
					k = int(b[0])
				case 2:
					k = int(le.Uint16(b))
				case 4:
					k = int(le.Uint32(b))
				}
			}
			if k < 0 || k >= pos.count {
				return errors.New("index outside POSITION")
			}
			face.Vertices[j] = base + k
		}
		l.faces = append(l.faces, face)
	}
	return nil
}
