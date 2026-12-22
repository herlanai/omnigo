package browser

import (
	"math"
	"testing"
)

func TestViewport(t *testing.T) {
	w, h, s, e := viewport(301, 299, 1.5)
	if e != nil || w != 452 || h != 449 || s != 1.5 {
		t.Fatal(w, h, s, e)
	}
	w, h, s, e = viewport(3840, 2160, 3)
	if e != nil || w*h > 16000000 || s < 1 {
		t.Fatal(w, h, s, e)
	}
	for _, bad := range []float64{0, -1, math.Inf(1), math.NaN()} {
		if _, _, _, err := viewport(1, 1, bad); err == nil {
			t.Fatal(bad)
		}
	}
	if _, _, _, err := viewport(8192, 8192, 1); err == nil {
		t.Fatal("no budget")
	}
}
