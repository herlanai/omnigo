package game

import (
	"image"
	"math"
	"slices"
	"testing"
	"time"
)

func TestSpaceQueries(t *testing.T) {
	s := Space2D{Solids: []Collider2D{
		{1, Box{Point{10, -1}, Point{1, 2}}, 1},
		{2, Box{Point{6, -1}, Point{1, 2}}, 3},
		{3, Box{Point{3, -1}, Point{1, 2}}, 2},
	}}
	h, ok := s.Raycast(Point{}, Point{12, 0}, 1)
	if !ok || h.Collider.ID != 2 || h.Fraction != .5 || h.Position != (Point{6, 0}) || h.Normal != (Point{-1, 0}) || h.TileLayer != -1 {
		t.Fatal(h)
	}
	h, ok = s.Raycast(Point{12, 0}, Point{11, 0}, 1)
	if !ok || h.Collider.ID != 1 || h.Fraction != 1 || h.Normal.X != 1 {
		t.Fatal(h)
	}
	h, ok = s.Raycast(Point{3.5, 0}, Point{12, 0}, 2)
	if !ok || h.Fraction != 0 || h.Normal != (Point{}) {
		t.Fatal(h)
	}
	for _, tc := range []struct {
		from, to Point
		mask     uint32
	}{
		{Point{}, Point{12, 0}, 0},
		{Point{0, -1}, Point{12, -1}, 3},
		{Point{3, 0}, Point{}, 2},
		{Point{}, Point{3, -1}, 2},
		{Point{}, Point{math.Inf(1), 0}, 1},
	} {
		if h, ok := s.Raycast(tc.from, tc.to, tc.mask); ok {
			t.Fatal(tc, h)
		}
	}
	h, ok = s.Sweep(Box{Point{}, Point{2, 1}}, Point{8, 0}, 1)
	if !ok || h.Collider.ID != 2 || h.Position.X != 4 || h.Fraction != .5 {
		t.Fatal(h)
	}
}

func TestCharacterSlide(t *testing.T) {
	s := Space2D{Solids: []Collider2D{
		{1, Box{Point{5, -10}, Point{.01, 30}}, 1},
		{2, Box{Point{-10, 8}, Point{30, 1}}, 1},
		{3, Box{Point{-10, -3}, Point{30, 1}}, 1},
	}}
	b := CharacterBody2D{Bounds: Box{Point{}, Point{1, 1}}, Mask: 1}
	step := func(v Point, pos, velocity Point, floor, wall, ceiling bool) {
		t.Helper()
		b.Velocity = v
		if err := b.MoveAndSlide(s, 100*time.Millisecond); err != nil {
			t.Fatal(err)
		}
		if b.Bounds.Min != pos || b.Velocity != velocity || b.OnFloor != floor || b.OnWall != wall || b.OnCeiling != ceiling {
			t.Fatalf("got %+v", b)
		}
	}
	step(Point{10000, 20}, Point{4, 2}, Point{0, 20}, false, true, false)
	step(Point{80, 90}, Point{4, 7}, Point{}, true, true, false)
	step(Point{}, Point{4, 7}, Point{}, true, true, false)
	step(Point{-20, -100}, Point{2, -2}, Point{-20, 0}, false, false, true)
	step(Point{100, 200}, Point{4, 7}, Point{}, true, true, false)
	b.Bounds.Min.X = 4.5
	before := b
	for _, dt := range []time.Duration{0, -1, time.Second, time.Millisecond} {
		if err := b.MoveAndSlide(s, dt); err == nil || b != before {
			t.Fatal("invalid move committed", dt, b)
		}
	}
}

func TestLiveTileContacts(t *testing.T) {
	m, _ := NewTileMap(6, 2)
	for x := 0; x < 5; x++ {
		m.Set(x, 1, 6)
	}
	s := Space2D{Tiles: []TileLayer2D{{m, Point{-10, -3}, Point{2, 3}, map[int]uint32{6: 4}}}}
	h, ok := s.Raycast(Point{-7, -2}, Point{-7, 0}, 4)
	if !ok || h.Cell != image.Pt(1, 1) || h.TileLayer != 0 || h.Normal.Y != -1 {
		t.Fatal(h)
	}
	b := CharacterBody2D{Bounds: Box{Point{-9, -1}, Point{1, 1}}, Mask: 4, Velocity: Point{20, 20}}
	for i := range 4 {
		if err := b.MoveAndSlide(s, time.Second/10); err != nil || b.Bounds.Min != (Point{float64(-7 + 2*i), -1}) || !b.OnFloor || b.OnWall {
			t.Fatal(i, b, err)
		}
		b.Velocity.Y = 20
	}
	m.Set(4, 1, -1)
	b.Velocity.X = 0
	if err := b.MoveAndSlide(s, time.Second/10); err != nil || b.OnFloor || b.Bounds.Min.Y != 1 {
		t.Fatal(b, err)
	}
	if _, ok := s.Raycast(Point{-1, -2}, Point{-1, 3}, 4); ok {
		t.Fatal("erased tile still blocks")
	}
}

func TestAreaTransitions(t *testing.T) {
	a := Area2D{Bounds: Box{Point{}, Point{2, 2}}, Mask: 1}
	bodies := []Collider2D{{8, a.Bounds, 1}, {2, a.Bounds, 1}, {4, a.Bounds, 2}}
	check := func(in, out []uint64) {
		t.Helper()
		enter, exit := a.Update(bodies)
		if !slices.Equal(in, enter) || !slices.Equal(out, exit) {
			t.Fatal(enter, exit)
		}
	}
	check([]uint64{8, 2}, nil)
	check(nil, nil)
	if !a.Contains(8) || a.Contains(4) {
		t.Fatal("mask")
	}
	a.Mask = 2
	check([]uint64{4}, []uint64{8, 2})
	bodies[2].Bounds.Min.X = 2
	check(nil, []uint64{4})
	bodies[2].Bounds.Min.X = 1
	check([]uint64{4}, nil)
	bodies = nil
	check(nil, []uint64{4})
	check(nil, nil)
}
