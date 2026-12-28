package ceraui

import (
	"cmp"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

// TreeItem.ID must be unique within a tree, regardless of nesting depth.
type TreeItem struct {
	ID, Label string
	Icon      ui.IconSource
	Children  []TreeItem
}
type TreeState struct {
	Value            string
	Expanded         map[string]bool
	OnChange         func(string)
	OnExpandedChange func(id string, expanded bool)
	Scroll           ui.ScrollState
}

func (t Theme) Tree(id, label string, state *TreeState, items []TreeItem) *ui.Element {
	if state == nil {
		panic("ceraui: missing tree state")
	}
	if state.Expanded == nil {
		state.Expanded = map[string]bool{}
	}
	type branch struct {
		key, name     string
		icon          ui.IconSource
		depth, parent int
		folder        bool
	}
	var rows []branch
	seen := map[string]bool{}
	var visit func([]TreeItem, int, int)
	visit = func(nodes []TreeItem, parent, depth int) {
		if depth > 64 {
			panic("ceraui: tree nesting exceeds 64 levels")
		}
		for _, node := range nodes {
			if node.ID == "" || seen[node.ID] {
				panic("ceraui: empty or duplicate tree item ID")
			}
			seen[node.ID] = true
			rows = append(rows, branch{node.ID, node.Label, node.Icon, depth, parent, len(node.Children) > 0})
			if len(node.Children) > 0 && state.Expanded[node.ID] {
				visit(node.Children, len(rows)-1, depth+1)
			}
		}
	}
	visit(items, -1, 0)
	pal := t.Palette()
	rowID := func(i int) string { return id + "/item/" + url.PathEscape(rows[i].key) }
	children := make([]*ui.Element, 0, len(rows))
	for i, b := range rows {
		selected, expanded := state.Value == b.key, b.folder && state.Expanded[b.key]
		selectItem := func() {
			if state.Value != b.key {
				state.Value = b.key
				if state.OnChange != nil {
					state.OnChange(b.key)
				}
			}
		}
		toggle := func() {
			if !b.folder {
				return
			}
			state.Expanded[b.key] = !state.Expanded[b.key]
			if state.OnExpandedChange != nil {
				state.OnExpandedChange(b.key, state.Expanded[b.key])
			}
		}
		row := rowID(i)
		parts := []*ui.Element{ui.Canvas(row+"/mark", "", func(p *ui.Painter, r ui.Rect) {
			c := pal.Muted
			if selected {
				c = pal.Accent
			}
			if !b.folder {
				chartDot(p, chartPoint{r.X + 7, r.Y + 7}, 2, c)
				return
			}
			if expanded {
				p.Line(r.X+3, r.Y+5, r.X+7, r.Y+9, 1.5, c)
				p.Line(r.X+7, r.Y+9, r.X+11, r.Y+5, 1.5, c)
			} else {
				p.Line(r.X+5, r.Y+3, r.X+9, r.Y+7, 1.5, c)
				p.Line(r.X+9, r.Y+7, r.X+5, r.Y+11, 1.5, c)
			}
		}).Width(14).Height(14)}
		if b.icon != nil {
			parts = append(parts, ui.Icon(row+"/icon", "", b.icon, ui.IconOptions{Size: 16, Color: pal.Ink}))
		}
		name := ui.Label(row+"/label", b.name).TextColor(pal.Ink).Grow(1)
		if selected {
			name.FontWeight(600)
		}
		parts = append(parts, name)
		action := ui.Row(row, parts...).Role("treeitem").Label(b.name).FocusGroup(id, selected).Expanded(expanded).
			Height(37.6).Gap(8).CornerRadius(14).BoxLayout(ui.BoxLayout{AlignItems: ui.BoxCenter, PaddingSet: true, PaddingLeft: 12 + float64(b.depth)*18, PaddingRight: 12}).
			WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
				if selected {
					t.paint(p, a.Bounds, keycap, 14)
				}
				return true
			}, false).
			OnActivate(func() { selectItem(); toggle() }).
			OnKey(func(e ui.KeyEvent) bool {
				target := -1
				switch e.Key {
				case "Up":
					target = i - 1
				case "Down":
					target = i + 1
				case "Home":
					target = 0
				case "End":
					target = len(rows) - 1
				case "Left":
					if expanded {
						toggle()
					} else {
						target = b.parent
					}
				case "Right":
					if expanded {
						target = i + 1
					} else {
						toggle()
					}
				case "Space":
					selectItem()
				default:
					if e.Command || e.Ctrl || e.Super || e.Alt || utf8.RuneCountInString(e.Key) != 1 {
						return false
					}
					for j := 1; j < len(rows); j++ {
						next := (i + j) % len(rows)
						if strings.HasPrefix(strings.ToLower(rows[next].name), strings.ToLower(e.Key)) {
							target = next
							break
						}
					}
				}
				if target >= 0 && target < len(rows) {
					e.RequestFocus(rowID(target))
				}
				return true
			})
		children = append(children, action)
	}
	tree := ui.ScrollArea(id, &state.Scroll, children...).Width(260).Height(min(300, 16+float64(len(rows))*37.6)).
		Role("tree").Label(label).FocusGroup(id, false).Gap(0).Padding(8).OverlayScrollbars(true).AutoHideScrollbars(true)
	if len(rows) > 0 {
		tree.FocusTarget(rowID(0))
	}
	return t.skin(tree, socket, 21)
}

// SplitterState uses percentages, with defaults of 50 and limits of 15..85.
// Specify either bound explicitly to override the default limits.
type SplitterState struct {
	Value, Min, Max, Default float64
	OnChange                 func(float64)
	drag, rtl, initialized   bool
	width, startX, original  float64
}

func (t Theme) Splitter(id, label string, state *SplitterState, before, after *ui.Element) *ui.Element {
	if state == nil {
		panic("ceraui: missing splitter state")
	}
	lo, hi := state.Min, state.Max
	if lo == 0 && hi == 0 {
		lo, hi = 15, 85
	}
	lo = max(0, min(100, chartFinite(lo)))
	hi = max(lo, min(100, chartFinite(hi)))
	fallback := state.Default
	if chartFinite(fallback) == 0 {
		fallback = 50
	}
	if !state.initialized {
		if chartFinite(state.Value) == 0 {
			state.Value = fallback
		}
		state.initialized = true
	}
	state.Value = max(lo, min(hi, chartFinite(state.Value)))
	set := func(n float64) {
		next := max(lo, min(hi, float64(int(n+.5))))
		if next != state.Value {
			state.Value = next
			if state.OnChange != nil {
				state.OnChange(next)
			}
		}
	}
	pane := func(child *ui.Element, suffix string, share float64) *ui.Element {
		col := ui.Column(id+suffix, ui.Row(id+suffix+"/content", child).BoxLayout(ui.BoxLayout{Justify: ui.BoxCenter})).
			BoxLayout(ui.BoxLayout{FillHeight: true, Justify: ui.BoxCenter}).Clip().Grow(max(.000001, share))
		return t.skin(col, socket, 18)
	}
	first := pane(before, "/before", state.Value)
	last := pane(after, "/after", 100-state.Value)
	// Retain only geometry; the Painter and child tree never escape the frame.
	parentX := 0.
	first.PaintSurface(func(_ *ui.Painter, r ui.Rect) { state.rtl = r.X > parentX+.5 })
	grip := ui.Canvas(id+"/divider", label, nil).Role("separator").Description(chartNumber(state.Value)+"%").Cursor("resize-ew").
		Width(28).BoxLayout(ui.BoxLayout{FillHeight: true}).CornerRadius(12).
		WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
			r := a.Bounds
			box := ui.Rect{X: r.X + r.W/2 - 5.5, Y: r.Y + r.H/2 - 22, W: 11, H: 44}
			m := keycap
			if a.Pressed {
				m = tinyInset
			}
			t.paint(p, box, m, 5.5)
			for i := -1; i <= 1; i++ {
				chartDot(p, chartPoint{box.X + 5.5, box.Y + 22 + 6*float64(i)}, 1.55, t.Palette().Accent)
			}
			return true
		}, false).
		OnKey(func(e ui.KeyEvent) bool {
			delta := 1.
			if e.Shift {
				delta = 10
			}
			if e.RTL {
				delta *= -1
			}
			switch e.Key {
			case "Left":
				set(state.Value - delta)
			case "Right":
				set(state.Value + delta)
			case "Home":
				set(lo)
			case "End":
				set(hi)
			case "Enter":
				set(fallback)
			default:
				return false
			}
			return true
		}).
		OnPointer(func(ev ui.PointerEvent, r ui.Rect) {
			switch ev.Kind {
			case "down":
				if ev.Clicks >= 2 {
					set(fallback)
					state.drag = false
					return
				}
				state.startX, state.original, state.drag = ev.X, state.Value, true
			case "move":
				if state.drag && state.width > 0 {
					dx := ev.X - state.startX
					if state.rtl {
						dx *= -1
					}
					set(state.original + 100*dx/state.width)
				}
			case "cancel":
				if state.drag {
					set(state.original)
				}
				state.drag = false
			case "up":
				state.drag = false
			}
		})
	return ui.Row(id, first, grip, last).Gap(0).Height(120).PaintSurface(func(_ *ui.Painter, r ui.Rect) { parentX = r.X; state.width = r.W - 28 })
}

type TimelineItem struct {
	Title, Description, Time string
	Current                  bool
}

func (t Theme) Timeline(id, label string, items []TimelineItem) *ui.Element {
	pal := t.Palette()
	rows := make([]*ui.Element, 0, len(items))
	for i, item := range items {
		prefix := fmt.Sprintf("%s/event/%d", id, i)
		content := []*ui.Element{ui.Row(prefix+"/line",
			ui.Label(prefix+"/title", item.Title).FontWeight(600).TextColor(pal.Ink).Wrap(true).Grow(1),
			ui.Text(prefix+"/time", item.Time).FontSize(12).TextColor(pal.Muted),
		).Gap(12).BoxLayout(ui.BoxLayout{AlignItems: ui.BoxCenter})}
		if item.Description != "" {
			content = append(content, ui.Text(prefix+"/description", item.Description).FontSize(12).TextColor(pal.Muted).Wrap(true))
		}
		bottom := 0.
		if i+1 < len(items) {
			bottom = 18
		}
		row := ui.Column(prefix, content...).Role("listitem").Label(item.Title).Checked(item.Current).Gap(4).
			BoxLayout(ui.BoxLayout{PaddingSet: true, PaddingLeft: 30, PaddingBottom: bottom}).
			WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
				r := a.Bounds
				if bottom > 0 {
					t.paint(p, ui.Rect{X: r.X + 6, Y: r.Y + 17, W: 3, H: r.H - 17}, tinyInset, 1.5)
				}
				t.paint(p, ui.Rect{X: r.X, Y: r.Y + 3, W: 15, H: 15}, keycap, -1)
				radius, ink := 2.25, pal.Muted
				if item.Current {
					radius, ink = 4.25, pal.Accent
				}
				chartDot(p, chartPoint{r.X + 7.5, r.Y + 10.5}, radius, ink)
				return true
			}, false)
		rows = append(rows, row)
	}
	return ui.Column(id, rows...).Width(260).Gap(0).Role("list").Label(label)
}

type DataColumn struct {
	Key, Label                string
	AlignEnd, NoSort, Numeric bool
}
type DataSort struct {
	Key        string
	Descending bool
}
type DataTableState struct {
	Sort         DataSort
	Locale       string
	OnSortChange func(DataSort)
	Scroll       ui.ScrollState
}

// DataTable takes strings keyed by DataColumn.Key. Numeric columns sort by
// parsed number, with nonnumbers after numbers in ascending order. Other
// columns use locale-aware, case-insensitive natural ordering. Sorting never
// reorders the caller's source.
func (t Theme) DataTable(id, caption string, state *DataTableState, columns []DataColumn, source []map[string]string) *ui.Element {
	if state == nil {
		panic("ceraui: missing data table state")
	}
	rows := slices.Clone(source)
	order := state.Sort
	for _, col := range columns {
		if col.Key != order.Key || col.NoSort || order.Key == "" {
			continue
		}
		compare := collate.New(language.Make(state.Locale), collate.Numeric, collate.Loose)
		slices.SortStableFunc(rows, func(a, b map[string]string) int {
			x, y := a[col.Key], b[col.Key]
			if order.Descending {
				x, y = y, x
			}
			if col.Numeric {
				u, ux := strconv.ParseFloat(x, 64)
				v, vy := strconv.ParseFloat(y, 64)
				switch {
				case ux == nil && vy == nil:
					return cmp.Compare(u, v)
				case ux == nil:
					return -1
				case vy == nil:
					return 1
				}
			}
			return compare.CompareString(x, y)
		})
		break
	}
	pal := t.Palette()
	cells := func(row int, items map[string]string) *ui.Element {
		prefix := fmt.Sprintf("%s/row/%d", id, row)
		height := 39.
		if row < 0 {
			prefix = id + "/head"
			height = 46
		}
		var cells []*ui.Element
		for i, col := range columns {
			key := prefix + "/" + strconv.Itoa(i)
			name := items[col.Key]
			weight := 500
			if row < 0 {
				name = col.Label
				weight = 600
			}
			label := ui.Text(key+"/value", name).FontSize(13).FontWeight(weight).TextColor(pal.Ink)
			content := []*ui.Element{label}
			sorts := row < 0 && !col.NoSort
			if sorts {
				content = append(content, ui.Canvas(key+"/sort", "", func(p *ui.Painter, r ui.Rect) {
					c := pal.Muted
					if order.Key == col.Key {
						c = pal.Accent
					}
					for _, sign := range []float64{-1, 1} {
						if order.Key == col.Key && (sign == 1) != order.Descending {
							continue
						}
						y := r.Y + 8 + 2*sign
						p.Line(r.X+3, y, r.X+6, y+sign*3, 1.6, c)
						p.Line(r.X+6, y+sign*3, r.X+9, y, 1.6, c)
					}
				}).Width(12).Height(16))
			}
			layout := ui.BoxLayout{PaddingSet: true, PaddingLeft: 13, PaddingRight: 13, AlignItems: ui.BoxCenter}
			if col.AlignEnd {
				layout.Justify = ui.BoxEnd
			}
			cell := ui.Row(key, content...).Height(height).Gap(5).BoxLayout(layout).Role("cell").Grow(1)
			if row < 0 {
				cell.Role("columnheader")
			}
			if sorts {
				cell.OnActivate(func() {
					state.Sort = DataSort{Key: col.Key, Descending: state.Sort.Key == col.Key && !state.Sort.Descending}
					if state.OnSortChange != nil {
						state.OnSortChange(state.Sort)
					}
				}).Label(col.Label).CornerRadius(4)
				if order.Key == col.Key {
					direction := "ascending"
					if order.Descending {
						direction = "descending"
					}
					cell.Description(direction)
				}
			}
			cells = append(cells, cell)
		}
		return ui.Row(prefix, cells...).Height(height).Gap(0).Role("row").PaintSurface(func(p *ui.Painter, r ui.Rect) {
			if row >= 0 {
				p.Line(r.X, r.Y+.5, r.X+r.W, r.Y+.5, 1, pal.Line)
				if x, y, ok := p.PointerPosition(); ok && r.Contains(x, y) {
					p.Fill(r, pal.Recess, 0)
				}
			}
		})
	}
	all := []*ui.Element{cells(-1, nil)}
	for i, row := range rows {
		all = append(all, cells(i, row))
	}
	return ui.ScrollArea(id, &state.Scroll, all...).Gap(0).Height(min(220, 46+39*float64(len(rows)))).OverlayScrollbars(true).AutoHideScrollbars(true).Role("table").Label(caption)
}
