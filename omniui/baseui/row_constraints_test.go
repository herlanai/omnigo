package baseui

import (
	"math"
	"testing"
)

func TestRowRedistributesConstrainedGrowth(t *testing.T) {
	for _, tc := range []struct {
		name                      string
		width                     float64
		weights, mins, maxs, want [3]float64
	}{
		{"maximum", 1000, [3]float64{1, 1, 1}, [3]float64{}, [3]float64{0, 200, 0}, [3]float64{400, 200, 400}},
		{"weighted", 1000, [3]float64{1, 1, 3}, [3]float64{}, [3]float64{0, 200, 0}, [3]float64{200, 200, 600}},
		{"minimum", 100, [3]float64{1, 1, 1}, [3]float64{60, 0, 0}, [3]float64{}, [3]float64{60, 20, 20}},
		{"mixed", 100, [3]float64{1, 9, 1}, [3]float64{80, 0, 0}, [3]float64{0, 10, 0}, [3]float64{80, 10, 10}},
		{"all capped", 100, [3]float64{1, 1, 1}, [3]float64{}, [3]float64{10, 10, 10}, [3]float64{10, 10, 10}},
		{"minimum overflow", 50, [3]float64{1, 1, 1}, [3]float64{30, 30, 30}, [3]float64{}, [3]float64{30, 30, 30}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, err := NewSurface(int(tc.width), 100, NewTheme(false))
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			children := []*Element{Column("a"), Column("b"), Column("c")}
			for i, c := range children {
				c.Grow(tc.weights[i]).BoxLayout(BoxLayout{MinWidth: tc.mins[i], MaxWidth: tc.maxs[i]})
			}
			if err := s.Mount(Row("row", children...).Gap(0)); err != nil {
				t.Fatal(err)
			}
			for i, c := range children {
				r, _ := s.Bounds(c.id)
				if math.Abs(r.W-tc.want[i]) > 1e-6 {
					t.Fatalf("child %s width %.2f, want %.2f", c.id, r.W, tc.want[i])
				}
			}
		})
	}
}
