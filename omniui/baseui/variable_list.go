package baseui

import (
	"math"
	"math/bits"
	"strconv"
)

// VariableListOptions uses RowHeight as an estimate and Height as the viewport.
// Measure returns the whole row height in DIP, including the 32 DIP selection
// button unless ContentOnly is true. It is called for the visible range and
// overscan on each build. Increase Revision when reordering, changing width,
// or invalidating measurements outside the viewport. Key and IndexOf together
// keep the reading position across insertions without walking the collection.
type VariableListOptions struct {
	VirtualListOptions
	Measure     func(index int) float64
	Revision    uint64
	IndexOf     func(key string) int
	FollowTail  bool
	ContentOnly bool
}

type VariableListState struct {
	VirtualListState
	rows                rowIndex
	revision            uint64
	lastY, maxY, within float64
	anchor              string
	ready               bool
}

// A sparse Fenwick tree stores only deviations from the default. A million
// rows require no up-front scan or allocation proportional to Count.
type rowIndex struct {
	n        int
	reveal   int // one-based row requested by keyboard navigation
	estimate float64
	delta    map[int]float64
	heights  map[int]float64
}

func (r *rowIndex) height(i int) float64 {
	if v, ok := r.heights[i]; ok {
		return v
	}
	return r.estimate
}
func (r *rowIndex) set(i int, value float64) {
	diff := value - r.height(i)
	if diff == 0 {
		return
	}
	if value == r.estimate {
		delete(r.heights, i)
	} else {
		r.heights[i] = value
	}
	// Populate future parents as well, so appending rows only changes n.
	for j := i + 1; j <= 100000000; j += j & -j {
		r.delta[j] += diff
		if r.delta[j] == 0 {
			delete(r.delta, j)
		}
	}
}
func (r *rowIndex) top(i int) float64 {
	y := float64(i) * r.estimate
	for j := i; j > 0; j -= j & -j {
		y += r.delta[j]
	}
	return y
}
func (r *rowIndex) at(y float64) int {
	if r.n == 0 {
		return 0
	}
	pos := 0
	for step := 1 << (bits.Len(uint(r.n)) - 1); step > 0; step >>= 1 {
		n := pos + step
		if n > r.n {
			continue
		}
		h := float64(step)*r.estimate + r.delta[n]
		if h <= y {
			pos = n
			y -= h
		}
	}
	return min(pos, r.n-1)
}

// VariableList builds only visible rows plus overscan. ContentOnly leaves all
// selection, keyboard and accessibility semantics to the caller's row.
func VariableList(id string, state *VariableListState, o VariableListOptions, item func(string, int) *Element) *Element {
	if state == nil || item == nil || o.Measure == nil || o.Count < 0 || o.Count > 100000000 || !finite(o.RowHeight) || o.RowHeight < 32 || o.RowHeight > 1e7 || !finite(o.Height) || o.Height <= 0 || o.Height > 16384 || o.Overscan < 0 || o.Overscan > 32 || !finite(state.Scroll.Y) {
		panic("baseui: invalid variable list")
	}
	r := &state.rows
	y := state.Scroll.Y
	key := o.Key
	if key == nil {
		key = strconv.Itoa
	}
	atTail := o.FollowTail && (!state.ready || y >= state.maxY-1)
	restore := -1
	if !state.ready || state.revision != o.Revision || r.n > o.Count || r.estimate != o.RowHeight {
		*r = rowIndex{n: o.Count, estimate: o.RowHeight, delta: make(map[int]float64), heights: make(map[int]float64)}
		if state.ready && y == state.lastY && o.IndexOf != nil && state.anchor != "" {
			i := o.IndexOf(state.anchor)
			if i >= 0 && i < o.Count && key(i) == state.anchor {
				restore = i
			}
		}
		state.revision = o.Revision
	}
	r.n = o.Count
	y = min(max(0, y), max(0, r.top(r.n)-o.Height))
	anchor := r.at(y)
	offset := y - r.top(anchor)
	if restore >= 0 {
		anchor, offset = restore, state.within
	}
	minimum := 32.
	if o.ContentOnly {
		minimum = 8
	}
	measure := func(i int) {
		h := o.Measure(i)
		if !finite(h) || h < minimum || h > 1e7 {
			panic("baseui: invalid measured row height")
		}
		r.set(i, h)
	}
	start, end := 0, 0
	if i := r.reveal - 1; i >= 0 && i < r.n {
		// An estimated jump (e.g. End) can miss the target by many
		// viewports once the intervening rows are measured.
		atTail = false
		measure(i)
		anchor, offset = i, 0
		for height := r.height(i); anchor > 0 && height < o.Height; {
			anchor--
			measure(anchor)
			height += r.height(anchor)
			offset = max(0, height-o.Height)
		}
	}
	r.reveal = 0
	if o.Count > 0 {
		if atTail {
			start = o.Count
			for height := 0.; start > 0 && height < o.Height; {
				start--
				measure(start)
				height += r.height(start)
			}
			for i := 0; i < o.Overscan && start > 0; i++ {
				start--
				measure(start)
			}
			end = o.Count
			y = max(0, r.top(end)-o.Height)
		} else {
			start = max(0, anchor-o.Overscan)
			for i := start; i <= anchor; i++ {
				measure(i)
			}
			y = r.top(anchor) + min(offset, math.Nextafter(r.height(anchor), 0))
			end = anchor + 1
			for end < o.Count && r.top(end) < y+o.Height {
				measure(end)
				end++
			}
			for i := 0; i < o.Overscan && end < o.Count; i++ {
				measure(end)
				end++
			}
			// A final row may shrink enough to expose earlier, unmeasured rows.
			if end == o.Count {
				for start > 0 && r.top(end)-r.top(start) < o.Height {
					start--
					measure(start)
				}
				y = min(y, max(0, r.top(end)-o.Height))
			}
		}
	}
	state.ready = true
	state.maxY = max(0, r.top(o.Count)-o.Height)
	state.lastY = y
	state.Scroll.Y = y
	state.anchor = ""
	if o.Count > 0 {
		i := r.at(y)
		state.anchor = key(i)
		state.within = y - r.top(i)
	}
	if o.ContentOnly {
		children := make([]*Element, 0, end-start+2)
		if start > 0 {
			children = append(children, Column(id+"/before").Height(r.top(start)))
		}
		seen := map[string]bool{}
		for i := start; i < end; i++ {
			k := key(i)
			if k == "" || seen[k] {
				panic("baseui: invalid row key")
			}
			seen[k] = true
			p := id + "/item/" + k
			children = append(children, Column(p, item(p+"/content", i)).Gap(0).Height(r.height(i)).Disabled(o.Disabled != nil && o.Disabled(i)))
		}
		if end < r.n {
			children = append(children, Column(id+"/after").Height(r.top(r.n)-r.top(end)))
		}
		return ScrollArea(id, &state.Scroll, children...).Height(o.Height).Gap(0).Role("list")
	}
	return virtualView(id, &state.VirtualListState, o.VirtualListOptions, 1, 0, 0, item, nil, &variableRange{r, start, end})
}

type variableRange struct {
	rows       *rowIndex
	start, end int
}
