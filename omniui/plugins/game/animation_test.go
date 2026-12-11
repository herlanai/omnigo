package game

import (
	"image"
	"math"
	"testing"
	"time"
)

func TestClip(t *testing.T) {
	a, b := image.Rect(0, 0, 8, 8), image.Rect(8, 0, 16, 8)
	frames := []Cel{{a, 2}, {b, 5}}
	c, err := NewClip(frames)
	if err != nil {
		t.Fatal(err)
	}
	frames[0].Source = b
	for _, q := range []struct {
		at   int
		loop bool
		want image.Rectangle
		done bool
	}{
		{-1, false, a, false}, {1, true, a, false}, {2, false, b, false}, {7, false, b, true}, {14, true, a, false}, {16, true, b, false},
	} {
		if got, done := c.Sample(time.Duration(q.at), q.loop); got != q.want || done != q.done {
			t.Fatal(q, got, done)
		}
	}
	for _, bad := range [][]Cel{nil, {{a, 0}}, {{a, math.MaxInt64}, {b, 1}}} {
		if _, err := NewClip(bad); err == nil {
			t.Fatal("invalid clip")
		}
	}
}
