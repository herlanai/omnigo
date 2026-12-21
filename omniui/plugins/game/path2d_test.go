package game

import (
	"image"
	"math/rand"
	"slices"
	"testing"
)

func TestWeightedPaths(t *testing.T) {
	var g AStarGrid2D
	m, _ := NewTileMap(5, 3)
	weight := func(tile int) uint16 {
		switch tile {
		case 1:
			return 0
		case 2:
			return 8
		}
		return 1
	}
	from, to := image.Pt(0, 1), image.Pt(4, 1)
	find := func() []image.Point { return g.FindPath(m, from, to, weight) }
	m.Set(2, 1, 2)
	path := find()
	if len(path) != 7 || path[0] != from || path[6] != to || slices.Contains(path, image.Pt(2, 1)) || !slices.Equal(path, find()) {
		t.Fatal(path)
	}
	for y := range 3 {
		m.Set(2, y, 1)
	}
	if p := find(); p != nil {
		t.Fatal(p)
	}
	m.Set(2, 1, -1)
	if p := find(); len(p) != 5 || p[2] != image.Pt(2, 1) || slices.Contains(path, p[2]) {
		t.Fatal(path, p)
	}
	g.Diagonal = true
	to = image.Pt(1, 0)
	if p := find(); len(p) != 2 {
		t.Fatal(p)
	}
	m.Set(0, 0, 1)
	if p := find(); len(p) != 3 {
		t.Fatal("cut corner", p)
	}
	m.Set(1, 1, 1)
	m.Set(0, 2, 1)
	if p := find(); p != nil {
		t.Fatal(p)
	}
	to = from
	if p := find(); !slices.Equal(p, []image.Point{from}) {
		t.Fatal(p)
	}
	m.Set(from.X, from.Y, 1)
	if p := find(); p != nil {
		t.Fatal(p)
	}
	if g.FindPath(nil, from, to, weight) != nil || g.FindPath(m, from, to, nil) != nil || g.FindPath(m, image.Pt(-1, 0), image.Pt(4, 1), weight) != nil {
		t.Fatal("invalid path")
	}
}

// Compare a reused search with independent relaxation of every legal edge
// on small grids, including changes in dimensions and costs between calls.
func TestGridOptimalCost(t *testing.T) {
	var g AStarGrid2D
	random := rand.New(rand.NewSource(87))
	weight := func(tile int) uint16 { return uint16(tile) }
	for trial := range 100 {
		m, _ := NewTileMap(3+random.Intn(6), 3+random.Intn(6))
		for i := range m.Tiles {
			m.Tiles[i] = random.Intn(5)
		}
		from, to := image.Point{}, image.Pt(m.Cols-1, m.Rows-1)
		m.Set(0, 0, 1)
		m.Set(to.X, to.Y, 1)
		g.Diagonal = trial%2 == 0
		if trial == 50 {
			g.search = ^uint32(0)
		}
		edge := func(a, b image.Point) int {
			d := b.Sub(a)
			if d.X < -1 || d.X > 1 || d.Y < -1 || d.Y > 1 || a == b || m.At(b.X, b.Y) <= 0 {
				return 0
			}
			if a.X == b.X || a.Y == b.Y {
				return 10 * m.At(b.X, b.Y)
			}
			if !g.Diagonal || m.At(a.X, b.Y) <= 0 || m.At(b.X, a.Y) <= 0 {
				return 0
			}
			return 14 * m.At(b.X, b.Y)
		}
		const unreachable = 1 << 30
		dist := make([]int, len(m.Tiles))
		for i := 1; i < len(dist); i++ {
			dist[i] = unreachable
		}
		for changed := true; changed; {
			changed = false
			for i, c := range dist {
				if c == unreachable {
					continue
				}
				a := image.Pt(i%m.Cols, i/m.Cols)
				for j := range dist {
					b := image.Pt(j%m.Cols, j/m.Cols)
					if w := edge(a, b); w > 0 && c+w < dist[j] {
						dist[j] = c + w
						changed = true
					}
				}
			}
		}
		path := g.FindPath(m, from, to, weight)
		got := unreachable
		if len(path) > 0 {
			if path[0] != from || path[len(path)-1] != to {
				t.Fatal(path)
			}
			got = 0
			for i := 1; i < len(path); i++ {
				w := edge(path[i-1], path[i])
				if w == 0 {
					t.Fatalf("illegal edge in %v", path)
				}
				got += w
			}
		}
		if want := dist[len(dist)-1]; want != got {
			t.Fatalf("trial %d: got %d, want %d, path %v", trial, got, want, path)
		}
	}
}

func BenchmarkGridLocalPath(b *testing.B) {
	m, _ := NewTileMap(1024, 1024)
	var grid AStarGrid2D
	find := func() []image.Point {
		return grid.FindPath(m, image.Pt(500, 500), image.Pt(516, 516), func(int) uint16 { return 1 })
	}
	if len(find()) != 33 {
		b.Fatal("unexpected path")
	}
	b.ReportAllocs()
	for b.Loop() {
		find()
	}
}
