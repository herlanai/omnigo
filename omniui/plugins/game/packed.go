package game

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
)

// Placement references a named resource. Parents precede their children.
// Offset and Angle (radians) are local to the parent.
type Placement struct {
	ID       string
	Parent   string `json:",omitempty"`
	Resource string
	Offset   Point
	Angle    float64 `json:",omitempty"`
}

// PackedScene stores a versioned 2D hierarchy with typed JSON resources.
// It can be cached using Assets[*PackedScene[T]] and LoadScene[T].
type PackedScene[T any] struct {
	Version   int
	Resources map[string]T
	Nodes     []Placement
}

// SceneInstance owns its data. Nodes within one instance share resources
// by key. World contains the initial global poses in the same order.
type SceneInstance[T any] struct {
	PackedScene[T]
	World []Placement
}

const sceneLimit = 8 << 20

func (s *PackedScene[T]) poses() ([]Placement, error) {
	if s == nil || s.Version != 1 || len(s.Nodes) == 0 || len(s.Nodes) > 65536 || len(s.Resources) > 65536 {
		return nil, errors.New("game: invalid scene version or size")
	}
	for k := range s.Resources {
		if k == "" {
			return nil, errors.New("game: unnamed resource")
		}
	}
	lookup := make(map[string]int, len(s.Nodes))
	world := make([]Placement, len(s.Nodes))
	for i, n := range s.Nodes {
		_, duplicate := lookup[n.ID]
		if _, ok := s.Resources[n.Resource]; !ok || duplicate || n.ID == "" {
			return nil, fmt.Errorf("game: invalid node or resource at index %d", i)
		}
		if n.Parent != "" {
			parent, ok := lookup[n.Parent]
			if !ok {
				return nil, fmt.Errorf("game: parent of %q must precede child", n.ID)
			}
			p := world[parent]
			sin, cos := math.Sincos(p.Angle)
			n.Offset = p.Offset.Add(Point{n.Offset.X*cos - n.Offset.Y*sin, n.Offset.X*sin + n.Offset.Y*cos})
			n.Angle += p.Angle
			n.Parent = ""
		}
		if !finitePoint(n.Offset) || math.IsNaN(n.Angle) || math.IsInf(n.Angle, 0) {
			return nil, fmt.Errorf("game: invalid pose of %q", n.ID)
		}
		lookup[n.ID] = i
		world[i] = n
	}
	return world, nil
}

func (s *PackedScene[T]) Encode() ([]byte, error) {
	if _, err := s.poses(); err != nil {
		return nil, err
	}
	data, err := json.Marshal(s)
	if len(data) > sceneLimit {
		return nil, errors.New("game: scene exceeds 8 MiB")
	}
	return data, err
}

func DecodeScene[T any](data []byte) (*PackedScene[T], error) {
	if len(data) > sceneLimit {
		return nil, errors.New("game: scene exceeds 8 MiB")
	}
	var s PackedScene[T]
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&s); err != nil {
		return nil, err
	}
	if dec.Decode(new(any)) != io.EOF {
		return nil, errors.New("game: trailing scene data")
	}
	if _, err := s.poses(); err != nil {
		return nil, err
	}
	return &s, nil
}

func LoadScene[T any](files fs.FS, name string) (*PackedScene[T], error) {
	if files == nil || !fs.ValidPath(name) {
		return nil, errors.New("game: invalid scene path")
	}
	f, err := files.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, sceneLimit+1))
	if err != nil {
		return nil, err
	}
	return DecodeScene[T](data)
}

// Instantiate deep-copies JSON data, including nested slices and maps.
func (s *PackedScene[T]) Instantiate() (*SceneInstance[T], error) {
	data, err := s.Encode()
	if err != nil {
		return nil, err
	}
	var out SceneInstance[T]
	if err = json.Unmarshal(data, &out.PackedScene); err != nil {
		return nil, err
	}
	out.World, err = out.poses()
	if err != nil {
		return nil, err
	}
	return &out, nil
}
