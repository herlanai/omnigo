package baseui

import (
	"math"
	"slices"
	"strings"
)

// Keep an immutable copy even when the application reuses a mutable slice.
// Equal input on a later build can reuse its validated IDs and folded labels.
type optionSet struct {
	items []Option
	index map[string]int
}

func newOptionSet(items []Option) *optionSet {
	set := &optionSet{items: items, index: make(map[string]int, len(items))}
	for i, o := range items {
		if _, exists := set.index[o.ID]; exists || o.ID == "" {
			panic("baseui: option IDs must be unique and nonempty")
		}
		set.index[o.ID] = i
	}
	return set
}

func (set *optionSet) enabled(id string) int {
	if i, ok := set.index[id]; ok && !set.items[i].Disabled {
		return i
	}
	return -1
}

type optionCache struct {
	source, filtered *optionSet
	folded           []string
	query            string
}

func (c *optionCache) snapshot(items []Option) *optionSet {
	if c.source == nil || !slices.Equal(items, c.source.items) {
		*c = optionCache{source: newOptionSet(slices.Clone(items))}
	}
	return c.source
}

func (c *optionCache) filter(query string) *optionSet {
	if query == "" {
		return c.source
	}
	query = strings.ToLower(query)
	if c.filtered != nil && query == c.query {
		return c.filtered
	}
	if c.folded == nil {
		c.folded = make([]string, len(c.source.items))
		for i, o := range c.source.items {
			c.folded[i] = strings.ToLower(o.Label)
		}
	}
	var matches []Option
	for i, label := range c.folded {
		if strings.Contains(label, query) {
			matches = append(matches, c.source.items[i])
		}
	}
	c.query = query
	c.filtered = newOptionSet(matches)
	return c.filtered
}

// Unlike an application-supplied virtual row, an option is a fixed-height
// leaf with a validated ID. The host can materialize it during relayout, so
// wheels, thumb drags and accessibility focus work without another Mount.
type optionRows struct {
	prefix string
	set    *optionSet
	build  func(int, Option) *Element
}

func (r *optionRows) lookup(id string) (int, bool) {
	key, ok := strings.CutPrefix(id, r.prefix)
	if !ok {
		return 0, false
	}
	i, ok := r.set.index[key]
	return i, ok
}

// Distinct list IDs can nest, and option keys may themselves contain
// slashes. Only overlapping namespaces require looking through the keys.
func (r *optionRows) conflict(other *optionRows) (string, bool) {
	if len(r.prefix) > len(other.prefix) {
		r, other = other, r
	}
	suffix, ok := strings.CutPrefix(other.prefix, r.prefix)
	if !ok {
		return "", false
	}
	for key := range r.set.index {
		if tail, ok := strings.CutPrefix(key, suffix); ok {
			if _, exists := other.set.index[tail]; exists {
				return r.prefix + key, true
			}
		}
	}
	return "", false
}

func optionViewport(id string, scroll *ScrollState, set *optionSet, empty string, build func(int, Option) *Element) *Element {
	v := ScrollArea(id+"/scroll", scroll).Height(min(280, float64(max(1, len(set.items)))*40)).Gap(2)
	v.menuStyled = true
	switch {
	case len(set.items) == 0:
		v.children = []*Element{Text(id+"/empty", empty)}
	case len(set.items) <= 32:
		for i, o := range set.items {
			v.children = append(v.children, build(i, o))
		}
	default:
		v.optionRows = &optionRows{prefix: id + "/option/", set: set, build: build}
	}
	return v
}

func (s *Surface) optionHeight() float64 {
	if m := s.theme.MenuStyle; m != nil && m.RowHeight > 0 {
		return m.RowHeight
	}
	return s.theme.Height
}

func (s *Surface) layoutOptions(e *Element, viewport, clip Rect, disabled bool, modal string) {
	rows := e.optionRows
	h := s.optionHeight()
	stride := h + e.gap
	n := len(rows.set.items)
	state := e.scroll
	state.maxX, state.X = 0, 0
	state.maxY = max(0, float64(n)*stride-e.gap-viewport.H)
	state.Y = max(0, min(state.Y, state.maxY))
	first := max(0, int(math.Floor(state.Y/stride))-1)
	end := min(n, int(math.Ceil((state.Y+viewport.H)/stride))+1)
	layout := func(i int) {
		row := rows.build(i, rows.set.items[i])
		row.readOnly = e.readOnly
		row.surfacePainter = e.surfacePainter
		row.animateSurface = e.animateSurface
		row.focusGroup = e.id
		y := viewport.Y + float64(i)*stride - state.Y
		s.layout(row, Rect{viewport.X, y, viewport.W, h}, intersect(viewport, clip), disabled, modal, e.id)
	}
	// Preserve off-screen keyboard focus without pinning intervening rows.
	focus, keep := rows.lookup(s.focus)
	if keep && focus < first {
		layout(focus)
	}
	for i := first; i < end; i++ {
		layout(i)
	}
	if keep && focus >= end {
		layout(focus)
	}
}

// Move a remote option into the materialized range before normal focus and
// clipping checks. Disabled IDs and rows in a different overlay stay inert.
func (s *Surface) revealOption(id string) {
	if id == "" {
		return
	}
	for _, item := range s.entries {
		e := item.element
		if e.optionRows == nil || item.disabled || !s.inScope(item) {
			continue
		}
		i, ok := e.optionRows.lookup(id)
		if !ok || e.optionRows.set.items[i].Disabled {
			continue
		}
		h := s.optionHeight()
		y := float64(i) * (h + e.gap)
		if y > e.scroll.Y {
			y -= max(0, s.scrollViewport(item).H-h)
		}
		e.scroll.Y = y
		s.relayout()
		return
	}
}

// Page through the default seven visible rows without wrapping past the
// first or last enabled choice. Arrow keys retain their wrapping behavior.
func listOptionKey(ev KeyEvent, at int, items []Option) int {
	if ev.Key != "PageDown" && ev.Key != "PageUp" {
		return optionKey(ev, at, items)
	}
	if at < 0 {
		return -1
	}
	delta := 1
	if ev.Key == "PageUp" {
		delta = -1
	}
	target := min(len(items)-1, max(0, at+7*delta))
	for i := target; i >= 0 && i < len(items); i += delta {
		if !items[i].Disabled {
			return i
		}
	}
	for i := target; i != at; i -= delta {
		if !items[i].Disabled {
			return i
		}
	}
	return at
}
