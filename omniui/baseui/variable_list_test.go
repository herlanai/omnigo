package baseui

import (
	"math/rand/v2"
	"strconv"
	"testing"
)

func TestSparseHeights(t *testing.T) {
	r := rowIndex{n: 997, estimate: 42, heights: map[int]float64{}, delta: map[int]float64{}}
	want := make([]int, r.n)
	for i := range want {
		want[i] = 42
	}
	gen := rand.New(rand.NewPCG(123, 55))
	for range 5000 {
		i, h := gen.IntN(r.n), 8+gen.IntN(200)
		r.set(i, float64(h))
		want[i] = h
		i = gen.IntN(r.n)
		y := 0
		for _, h := range want[:i] {
			y += h
		}
		if r.top(i) != float64(y) || r.at(float64(y)) != i || r.at(float64(y+want[i])-0.5) != i {
			t.Fatal(i, y)
		}
	}
}
func TestVariableListAnchorAndTail(t *testing.T) {
	s := surface(t)
	state := &VariableListState{}
	shift, measured := 0, 0
	o := VariableListOptions{VirtualListOptions: VirtualListOptions{Count: 1000000, Height: 240, RowHeight: 60, Overscan: 2, Key: func(i int) string { return strconv.Itoa(i - shift) }}, IndexOf: func(key string) int { i, _ := strconv.Atoi(key); return i + shift }, ContentOnly: true, Measure: func(i int) float64 { measured++; return float64(42 + (i-shift)%5*10) }}
	build := func() {
		measured = 0
		mount(t, s, VariableList("v", state, o, func(id string, i int) *Element { return Text(id, "row") }))
		if measured > 16 {
			t.Fatal("offscreen measurement", measured)
		}
	}
	state.Scroll.Y = 30000011
	build()
	before, ok := s.Bounds("v/item/500000")
	if !ok || before.Y != -11 {
		t.Fatal(before, state.Scroll.Y)
	}
	shift = 30
	o.Count += shift
	o.Revision++
	build()
	if after, ok := s.Bounds("v/item/500000"); !ok || after != before {
		t.Fatal(after, before)
	}
	o.FollowTail = true
	state.Scroll.Y = state.maxY
	build()
	if state.Scroll.Y != state.maxY {
		t.Fatal("tail")
	}
	o.Count += 2
	build()
	if state.Scroll.Y != state.maxY {
		t.Fatal("append")
	}
	state.Scroll.Y -= 111
	build()
	old := state.anchor
	o.Count++
	build()
	if state.anchor != old || state.Scroll.Y == state.maxY {
		t.Fatal("lost reading position")
	}
	o.Count = 0
	build()
	if state.Scroll.Y != 0 {
		t.Fatal(state.Scroll)
	}
}
func TestVariableListKeyboard(t *testing.T) {
	s := surface(t)
	state := &VariableListState{}
	o := VariableListOptions{VirtualListOptions: VirtualListOptions{Count: 10000, RowHeight: 76, Height: 240, Overscan: 1}, Measure: func(i int) float64 { return 1050 + float64(i%2)*30 }}
	build := func() {
		mount(t, s, VariableList("v", state, o, func(id string, i int) *Element { return Text(id, "details") }))
	}
	build()
	s.Focus("v/item/0/select")
	s.Key(KeyEvent{Key: "End"})
	build()
	if s.Focused() != "v/item/9999/select" {
		t.Fatal(s.Focused(), state.Scroll.Y)
	}
}

func TestTallAnchorSurvivesPrepend(t *testing.T) {
	var state VariableListState
	shift := 0
	opt := VariableListOptions{VirtualListOptions: VirtualListOptions{Count: 100, Height: 240, RowHeight: 64, Key: func(i int) string { return strconv.Itoa(i - shift) }}, ContentOnly: true, IndexOf: func(k string) int { i, _ := strconv.Atoi(k); return i + shift }, Measure: func(i int) float64 {
		if i == shift {
			return 1000
		}
		return 64
	}}
	build := func() { VariableList("v", &state, opt, func(id string, i int) *Element { return Text(id, "row") }) }
	build()
	state.Scroll.Y = 756
	build()
	shift = 10
	opt.Count += 10
	opt.Revision++
	build()
	if state.within != 756 || state.anchor != "0" {
		t.Fatal(state.anchor, state.within)
	}
}
