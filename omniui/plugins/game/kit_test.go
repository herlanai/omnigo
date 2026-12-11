package game

import (
	"encoding/json"
	"image"
	"io/fs"
	"testing"
	"testing/fstest"
	"time"
)

func TestTileData(t *testing.T) {
	sheet := SpriteSheet{image.NewNRGBA(image.Rect(2, 4, 34, 36)), image.Pt(16, 16)}
	if b, ok := sheet.Region(3); !ok || b.Min != image.Pt(18, 20) {
		t.Fatal(b, ok)
	}
	m, err := NewTileMap(3, 2)
	if err != nil {
		t.Fatal(err)
	}
	m.Set(1, 1, 3)
	m.Set(2, 1, 0)
	n := 0
	m.Visit(image.Rect(-5, 0, 2, 5), func(x, y, i int) {
		n++
		if i != 3 {
			t.Fatal(i)
		}
	})
	if n != 1 || m.Set(3, 2, 0) {
		t.Fatal(n)
	}
	data, _ := json.Marshal(m)
	loaded, err := DecodeMap(data, sheet)
	if err != nil || loaded.At(1, 1) != 3 {
		t.Fatal(err)
	}
	m.Set(0, 0, 4)
	data, _ = json.Marshal(m)
	if _, err := DecodeMap(data, sheet); err == nil {
		t.Fatal("invalid tile")
	}
}
func TestGameTools(t *testing.T) {
	loaded, released := 0, 0
	a := Assets[[]byte]{FS: fstest.MapFS{"a": {Data: []byte("test")}}, Load: func(f fs.FS, n string) ([]byte, error) { loaded++; return fs.ReadFile(f, n) }, Release: func([]byte) { released++ }}
	for range 2 {
		if _, err := a.Get("a"); err != nil {
			t.Fatal(err)
		}
	}
	if len(a.Names()) != 1 {
		t.Fatal(a.Names())
	}
	a.Clear()
	a.Clear()
	if loaded != 1 || released != 1 {
		t.Fatal(loaded, released)
	}
	var profiler Profiler
	for i := range 130 {
		profiler.Record(Sample{Frame: time.Duration(i) * time.Millisecond})
	}
	if r := profiler.Report(100 * time.Millisecond); r.Frames != 120 || r.P95 != 123*time.Millisecond || r.OverBudget != 29 {
		t.Fatal(r)
	}
	p := Particles{Limit: 1, Gravity: Point{Y: 2}}
	v := Particle{Life: time.Second * 2, Radius: 1}
	if !p.Emit(v) || p.Emit(v) {
		t.Fatal("particle limit")
	}
	p.Step(time.Second)
	if p.Live()[0].Position.Y != 1 {
		t.Fatal(p.Live())
	}
	p.Step(time.Second)
	if len(p.Live()) != 0 {
		t.Fatal("dead particle")
	}
	trail := NewTrail(3)
	for i := range 5 {
		trail.Push(Point{X: float64(i)})
	}
	x := 2.
	trail.Segments(func(a, b Point, k float64) {
		if a.X != x || b.X != x+1 {
			t.Fatal(a, b)
		}
		x++
	})
	if x != 4 {
		t.Fatal(x)
	}
}
