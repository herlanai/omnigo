package marbledrop

import (
	"math"
	"testing"
	"time"
)

func TestPuzzle(t *testing.T) {
	l, err := load(Default)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i <= 6; i++ {
		l.Nodes[1].Angle = float64(i) * math.Pi / 36
		r, err := launch(l)
		if err != nil {
			t.Fatal(err)
		}
		for range 500 {
			r.tick(time.Second / 60)
		}
		if r.done == "" || (r.done == "命中！") != (i >= 2 && i <= 5) {
			t.Fatal(i, r.done, r.world.Body("ball").GetPosition())
		}
	}
}

func TestSaveAndReload(t *testing.T) {
	b, err := New(Default, true)
	if err != nil {
		t.Fatal(err)
	}
	path := t.TempDir() + "/level.json"
	b.editor.Nodes[1].Angle = .25
	if err = b.write(path); err != nil {
		t.Fatal(err)
	}
	b.editor.Nodes[1].Angle = .5
	if err = b.read(path); err != nil {
		t.Fatal(err)
	}
	if err = b.replace([]byte("{}")); err == nil || b.level.Nodes[1].Angle != .25 {
		t.Fatal("bad import mutated scene")
	}
	b.start()
	if b.active == nil {
		t.Fatal(b.message)
	}
	for range 60 {
		b.active.tick(time.Second / 60)
	}
	if b.editor.Nodes[0].Offset != b.level.Nodes[0].Offset || b.level.Nodes[0].Offset.Y != 1.4 {
		t.Fatal("mutated scene during preview")
	}
}
