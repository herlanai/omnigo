package game

import (
	"testing"
	"time"
)

func TestWorldStepAndDetach(t *testing.T) {
	root := Node[Point]{Local: Point{X: 2}}
	child := root.Add(Point{Y: 1})
	leaf := child.Add(Point{X: -1})
	child.Update = func(p *Point, dt time.Duration) { p.Y += dt.Seconds() }
	root.Step(time.Second)
	var positions []Point
	root.Walk(Point{}, Point.Add, func(_ *Node[Point], p Point) { positions = append(positions, p) })
	if len(positions) != 3 || positions[2] != (Point{1, 2}) || root.Remove(leaf) || !root.Remove(child) || root.Remove(child) {
		t.Fatal(positions)
	}
}

func TestBoxContacts(t *testing.T) {
	box := Box{Size: Point{1, 1}}
	for _, tc := range []struct {
		b   Box
		hit bool
	}{{box, true}, {Box{Point{1, 0}, Point{1, 1}}, false}, {Box{Point{.5, .5}, Point{}}, false}} {
		if box.Overlaps(tc.b) != tc.hit {
			t.Fatal(tc)
		}
	}
}
