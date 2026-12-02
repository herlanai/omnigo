package game

import (
	"testing"
	"time"
)

func BenchmarkScene10000(b *testing.B) {
	var root Node[Point]
	for x := range 100 {
		group := root.Add(Point{X: float64(x)})
		for y := range 100 {
			child := group.Add(Point{Y: float64(y)})
			child.Update = func(p *Point, dt time.Duration) { p.X += dt.Seconds() }
		}
	}
	b.ReportAllocs()
	var total float64
	for b.Loop() {
		root.Step(time.Second / 60)
		root.Walk(Point{}, Point.Add, func(_ *Node[Point], p Point) { total += p.X })
	}
	if total == 0 {
		b.Fatal("empty scene")
	}
}
