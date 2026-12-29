package baseui

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// VirtualListState is UI-goroutine owned. Selection follows the application's
// stable Key, while Scroll is an explicit pixel offset. Rebuild after events.
type VirtualListState struct {
	Scroll   ScrollState
	Selected string
}
type VirtualListOptions struct {
	Count             int
	RowHeight, Height float64
	Overscan          int
	Key               func(int) string
	Label             func(int) string
	Disabled          func(int) bool
	OnSelect          func(int)
	OnActivate        func(int)
}
type GridViewOptions struct {
	VirtualListOptions
	Width, MinWidth, Gap float64
}

// VirtualList builds only the fixed-height rows intersecting its viewport plus
// overscan. Item receives a stable, unique ID for its subtree. See VariableList
// for measured heights and anchor correction after insertion.
func VirtualList(id string, state *VirtualListState, o VirtualListOptions, item func(string, int) *Element) *Element {
	if item == nil {
		panic("baseui: invalid virtual list")
	}
	return virtualView(id, state, o, 1, 0, 0, item, nil, nil)
}

// VirtualTextList uses Label as the visible row and accessibility label.
// It retains VirtualList selection, focus, key handling and disabled state
// without building extra containers for rows that have no detail controls.
func VirtualTextList(id string, state *VirtualListState, o VirtualListOptions) *Element {
	return virtualView(id, state, o, 1, 0, 0, nil, nil, nil)
}

// GridView virtualizes complete rows of fixed-height cells. Width is the actual
// viewport width; rebuild with the new Width when the host resizes the viewport.
func GridView(id string, state *VirtualListState, o GridViewOptions, item func(string, int) *Element) *Element {
	if item == nil || !finite(o.Width) || !finite(o.MinWidth) || !finite(o.Gap) || o.Width <= 10 || o.MinWidth <= 0 || o.Gap < 0 {
		panic("baseui: invalid virtual grid geometry")
	}
	columns := max(1, int(math.Floor((o.Width-10+o.Gap)/(o.MinWidth+o.Gap))))
	if columns > 128 {
		panic("baseui: virtual grid exceeds 128 columns")
	}
	return virtualView(id, state, o.VirtualListOptions, columns, o.Width, o.Gap, item, nil, nil)
}
func virtualView(id string, state *VirtualListState, o VirtualListOptions, columns int, width, gap float64, item func(string, int) *Element, prior *Element, measured *variableRange) *Element {
	if state == nil || o.Count < 0 || o.Count > 100000000 || !finite(o.RowHeight) || o.RowHeight < 32 || !finite(o.Height) || o.Height <= 0 || o.Height > 16384 || o.Overscan < 0 || o.Overscan > 32 || !finite(state.Scroll.Y) {
		panic("baseui: invalid virtual list")
	}
	rows := (o.Count + columns - 1) / columns
	stride := o.RowHeight + gap
	total := max(0, float64(rows)*stride-gap)
	if measured != nil {
		total = measured.rows.top(rows)
	}
	state.Scroll.Y = max(0, min(state.Scroll.Y, max(0, total-o.Height)))
	start := max(0, int(math.Floor(state.Scroll.Y/stride))-o.Overscan)
	end := min(rows, int(math.Ceil((state.Scroll.Y+o.Height)/stride))+o.Overscan)
	if measured != nil {
		start, end = measured.start, measured.end
	}
	topOf := func(row int) float64 {
		if measured != nil {
			return measured.rows.top(row)
		}
		return float64(row) * stride
	}
	heightOf := func(row int) float64 {
		if measured != nil {
			return measured.rows.height(row)
		}
		return o.RowHeight
	}
	if (end-start)*columns > 4096 {
		panic("baseui: virtual viewport exceeds 4096 items")
	}
	key := func(i int) string {
		if o.Key != nil {
			return o.Key(i)
		}
		return strconv.Itoa(i)
	}
	label := func(i int) string {
		if o.Label != nil {
			return o.Label(i)
		}
		return fmt.Sprintf("Item %d", i+1)
	}
	disabled := func(i int) bool { return o.Disabled != nil && o.Disabled(i) }
	selectItem := func(i int) {
		k := key(i)
		changed := state.Selected != k
		state.Selected = k
		if changed && o.OnSelect != nil {
			o.OnSelect(i)
		}
	}
	reveal := func(i int) {
		top := topOf(i / columns)
		if top < state.Scroll.Y {
			state.Scroll.Y = top
		}
		h := min(heightOf(i/columns), o.Height)
		if top+h > state.Scroll.Y+o.Height {
			if measured != nil {
				measured.rows.reveal = i + 1
			}
			state.Scroll.Y = top + h - o.Height
		}
	}
	capacity := end - start + 2
	if item != nil {
		capacity += end - start
	}
	children := make([]*Element, 0, capacity)
	if start > 0 {
		children = append(children, Column(id+"/before").Height(topOf(start)))
	}
	seen := map[string]bool{}
	for row := start; row < end; row++ {
		cells := []*Element{}
		for col := 0; col < columns; col++ {
			i := row*columns + col
			if i >= o.Count {
				cells = append(cells, Column(fmt.Sprintf("%s/empty/%d", id, col)).Grow(1))
				continue
			}
			k := key(i)
			if o.Key != nil {
				if k == "" || seen[k] {
					panic("baseui: empty or duplicate virtual item key")
				}
				seen[k] = true
			}
			if prior != nil {
				old := prior.virtualList
				if i >= old.start && i < old.end {
					at := i - old.start
					// Custom rows alternate with gap elements.
					if item != nil {
						at *= 2
					}
					if old.start > 0 {
						at++
					}
					row := prior.children[at]
					if item != nil {
						cell := row.children[0]
						if (o.Key == nil || cell.id == id+"/item/"+k) && cell.children[0].selected == (state.Selected == k) && cell.disabled == disabled(i) {
							children = append(children, row)
							if i+1 < o.Count {
								children = append(children, prior.children[at+1])
							}
							continue
						}
					} else if (o.Key == nil || row.id == id+"/item/"+k+"/select") && row.selected == (state.Selected == k) && row.disabled == disabled(i) {
						children = append(children, row)
						continue
					}
				}
			}
			prefix := id + "/item/" + k
			choose := Button(prefix+"/select", label(i), func() { selectItem(i) }).Variant(Ghost).Height(32).Role("option")
			choose.selected = state.Selected == k
			choose.alignStart = true
			choose.focusGroup = id
			choose.onKey = func(ev KeyEvent) bool {
				target := i
				direction := 1
				switch ev.Key {
				case "Up":
					target -= columns
					direction = -1
				case "Down":
					target += columns
				case "Left":
					if columns == 1 {
						return false
					}
					target--
					direction = -1
				case "Right":
					if columns == 1 {
						return false
					}
					target++
				case "Home":
					target = 0
				case "End":
					target = o.Count - 1
					direction = -1
				case "PageUp":
					target -= max(1, int(o.Height/stride)) * columns
					direction = -1
				case "PageDown":
					target += max(1, int(o.Height/stride)) * columns
				case "Enter":
					selectItem(i)
					if !ev.Repeat && o.OnActivate != nil {
						o.OnActivate(i)
					}
					return true
				default:
					return false
				}
				target = max(0, min(o.Count-1, target))
				for target >= 0 && target < o.Count && disabled(target) {
					target += direction
				}
				if target >= 0 && target < o.Count {
					selectItem(target)
					reveal(target)
					ev.RequestFocus(id + "/item/" + key(target) + "/select")
				}
				return true
			}
			if item == nil {
				children = append(children, choose.Height(o.RowHeight).Disabled(disabled(i)))
				continue
			}
			content := item(prefix+"/content", i)
			if content == nil {
				panic("baseui: nil virtual item")
			}
			cells = append(cells, Column(prefix, choose, content).Gap(0).Height(heightOf(row)).Grow(1).Disabled(disabled(i)))
		}
		if item == nil || len(cells) == 0 {
			continue
		}
		children = append(children, Row(fmt.Sprintf("%s/row/%d", id, row), cells...).Gap(gap).Height(heightOf(row)))
		if row < rows-1 {
			children = append(children, Column(fmt.Sprintf("%s/gap/%d", id, row)).Height(gap))
		}
	}
	if end < rows {
		children = append(children, Column(id+"/after").Height(total-topOf(end)))
	}
	root := ScrollArea(id, &state.Scroll, children...).Gap(0).Height(o.Height).Role("listbox")
	root.skipTab = o.Count > 0
	if columns == 1 && width == 0 && measured == nil {
		root.virtualList = &virtualListSnapshot{state: state, options: o, start: start, end: end, item: item, selected: state.Selected}
	}
	if width > 0 {
		root.Width(width)
	}
	return root
}

type virtualListSnapshot struct {
	state      *VirtualListState
	options    VirtualListOptions
	start, end int
	item       func(string, int) *Element
	selected   string
}

// ScrollVirtualList scrolls a mounted fixed-height VirtualList or
// VirtualTextList. The row builder is called only for entering or changed
// rows. Mount a fresh view when the data, options or callbacks change.
func (s *Surface) ScrollVirtualList(id string, y float64) (err error) {
	at, ok := s.index[id]
	if s.closed || !ok || !finite(y) {
		return errors.New("baseui: invalid virtual scroll")
	}
	root := s.entries[at].element
	v := root.virtualList
	if v == nil {
		return errors.New("baseui: expected mounted fixed-height virtual list")
	}
	if s.entries[at].disabled || root.readOnly {
		return nil
	}
	if v.item == nil {
		return s.ScrollVirtualTextList(id, y)
	}
	o := v.options
	y = max(0, min(y, max(0, float64(o.Count)*o.RowHeight-o.Height)))
	first := max(0, int(math.Floor(y/o.RowHeight))-o.Overscan)
	end := min(o.Count, int(math.Ceil((y+o.Height)/o.RowHeight))+o.Overscan)
	old := v.state.Scroll.Y
	v.state.Scroll.Y = y
	if first == v.start && end == v.end && v.selected == v.state.Selected {
		s.relayout()
		s.syncHover()
		return nil
	}
	var next *Element
	if err = guarded(func() { next = virtualView(id, v.state, o, 1, 0, 0, v.item, root, nil) }); err != nil {
		v.state.Scroll.Y = old
		return err
	}
	prior := s.root
	if err = s.mount(prior, root, next); err != nil && prior == s.root {
		v.state.Scroll.Y = old
	}
	return err
}

// ScrollVirtualTextList updates a mounted VirtualTextList in logical pixels.
// Only entering rows need labels. Mount again when the data or options change.
func (s *Surface) ScrollVirtualTextList(id string, y float64) (err error) {
	at, ok := s.index[id]
	if s.closed || !ok || !finite(y) {
		return errors.New("baseui: invalid virtual text scroll")
	}
	root := s.entries[at].element
	v := root.virtualList
	if v == nil || v.item != nil {
		return errors.New("baseui: expected mounted virtual text list")
	}
	if s.entries[at].disabled || root.readOnly {
		return nil
	}
	old := v.state.Scroll.Y
	v.state.Scroll.Y = y
	var next *Element
	if err = guarded(func() {
		next = virtualView(id, v.state, v.options, 1, 0, 0, nil, root, nil)
	}); err != nil {
		v.state.Scroll.Y = old
		return err
	}
	// Check the entire snapshot including hidden siblings before swapping
	// children. A future row key can collide with an unrelated control.
	ids := make(map[string]bool, len(next.children))
	for _, child := range next.children {
		ids[child.id] = true
	}
	var conflict func(*Element) bool
	conflict = func(e *Element) bool {
		if e == root {
			return false
		}
		if ids[e.id] || (e.kind == PopupKind && !e.hidden && !ids[e.anchor] && e.anchor != id && s.within(e.anchor, id)) {
			return true
		}
		if e.optionRows != nil {
			for nextID := range ids {
				if _, ok := e.optionRows.lookup(nextID); ok {
					return true
				}
			}
		}
		if e.scrollDecor != nil && e.scrollDecor.gutter != nil {
			for nextID := range ids {
				if strings.HasPrefix(nextID, e.id+"/gutter/") {
					return true
				}
			}
		}
		for _, c := range e.children {
			if conflict(c) {
				return true
			}
		}
		return false
	}
	if conflict(s.root) {
		v.state.Scroll.Y = old
		return errors.New("baseui: conflicting row ID or dangling popup anchor")
	}
	for _, child := range next.children {
		if i, found := s.index[child.id]; found && s.entries[i].element == child {
			continue
		}
		child.readOnly = root.readOnly
		if len(root.children) > 0 {
			child.surfacePainter = root.children[0].surfacePainter
		}
		child.applyStyle(s.theme)
	}
	root.children, root.virtualList = next.children, next.virtualList
	s.relayout()
	s.updateLayerFocus()
	if !s.focusEligible(s.focus) {
		s.focus = ""
	}
	if _, ok := s.enabled(s.pressed); !ok {
		s.pressed = ""
	}
	s.syncHover()
	return nil
}
