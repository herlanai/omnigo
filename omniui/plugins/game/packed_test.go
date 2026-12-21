package game

import (
	"math"
	"testing"
	"testing/fstest"
)

func TestSceneResources(t *testing.T) {
	p := PackedScene[[]int]{Version: 1, Resources: map[string][]int{"gem": {3, 7}}, Nodes: []Placement{{ID: "a", Resource: "gem", Offset: Point{2, 3}, Angle: math.Pi / 2}, {ID: "b", Parent: "a", Resource: "gem", Offset: Point{2, 0}}}}
	raw, err := p.Encode()
	if err != nil {
		t.Fatal(err)
	}
	cache := Assets[*PackedScene[[]int]]{FS: fstest.MapFS{"level": {Data: raw}}, Load: LoadScene[[]int]}
	src, err := cache.Get("level")
	if err != nil {
		t.Fatal(err)
	}
	first, err := src.Instantiate()
	if err != nil {
		t.Fatal(err)
	}
	second, err := src.Instantiate()
	if err != nil {
		t.Fatal(err)
	}
	first.Resources["gem"][0] = 8
	if second.Resources["gem"][0] != 3 || src.Resources["gem"][0] != 3 || first.World[1].Offset != (Point{2, 5}) {
		t.Fatal(first, second)
	}
	for _, bad := range []Placement{{ID: "a", Resource: "gem"}, {ID: "b", Resource: "bad"}, {ID: "b", Resource: "gem", Parent: "b"}} {
		p.Nodes[1] = bad
		if _, err := p.Encode(); err == nil {
			t.Fatal("invalid scene accepted")
		}
	}
	if _, err := DecodeScene[[]int](append(raw, '1')); err == nil {
		t.Fatal("trailing data")
	}
}
