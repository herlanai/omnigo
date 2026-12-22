package baseui

import (
	"math"
	"slices"
	"strings"
)

// Track describes one dimension of TrackGrid. Its zero value fits content.
type Track struct {
	size, weight   float64
	fixed, content bool
}

// Fixed reserves a fixed number of logical pixels.
func Fixed(pixels float64) Track { return Track{size: pixels, fixed: true} }

// Fr receives a weighted share of space left after fixed and fitted tracks.
func Fr(weight float64) Track {
	if !finite(weight) || weight <= 0 {
		panic("baseui: invalid fractional track")
	}
	return Track{weight: weight}
}

// FitContent sizes the track to its children's natural dimensions.
func FitContent() Track { return Track{} }

// Min imposes a floor even when it makes the grid overflow its viewport.
func (t Track) Min(pixels float64) Track {
	if !finite(pixels) || pixels < 0 {
		panic("baseui: invalid track minimum")
	}
	t.size = max(t.size, pixels)
	return t
}

// MinContent lets intrinsic content set a fractional track's minimum.
func (t Track) MinContent() Track { t.content = true; return t }

// GridAlignment positions a child within its cell. The default inherits the
// container setting, which stretches children without explicit dimensions.
type GridAlignment uint8

const (
	GridInherit GridAlignment = iota
	GridStretch
	GridStart
	GridCenter
	GridEnd
)

type GridOptions struct {
	Columns, Rows []Track
	// AutoColumnWidth adapts the count of equal columns to the available
	// width. Set either this or Columns. The default is one flexible column.
	AutoColumnWidth          float64
	ColumnGap, RowGap        float64
	JustifyItems, AlignItems GridAlignment
}

// GridCell positions are one-based. Zero requests automatic placement.
// Spans default to one. A span of -1 extends through the last defined track.
type GridCell struct {
	Child                            *Element
	Column, Row, ColumnSpan, RowSpan int
	JustifySelf, AlignSelf           GridAlignment
}

type gridSpec struct {
	GridOptions
	cells []GridCell
}

// TrackGrid places finite content in row-major order. Additional rows fit
// their content. Explicit cells reserve their space before automatic cells.
// Source order controls focus and painting, independent of visual placement.
func TrackGrid(id string, options GridOptions, cells ...GridCell) *Element {
	o := options
	if len(o.Columns) > 128 || len(o.Rows) > 128 || o.AutoColumnWidth > 0 && len(o.Columns) > 0 || o.JustifyItems > GridEnd || o.AlignItems > GridEnd {
		panic("baseui: invalid grid options")
	}
	for _, v := range []float64{o.AutoColumnWidth, o.ColumnGap, o.RowGap} {
		if !finite(v) || v < 0 {
			panic("baseui: invalid grid metric")
		}
	}
	for _, list := range [][]Track{o.Columns, o.Rows} {
		for _, t := range list {
			if !finite(t.size) || t.size < 0 {
				panic("baseui: invalid track size")
			}
		}
	}
	o.Columns = slices.Clone(o.Columns)
	o.Rows = slices.Clone(o.Rows)
	spec := &gridSpec{GridOptions: o, cells: slices.Clone(cells)}
	children := make([]*Element, len(cells))
	rowBudget := 0
	for i, c := range cells {
		if c.Child == nil || c.Column < 0 || c.Column > 128 || c.Row < 0 || c.Row > 100000 || c.ColumnSpan < -1 || c.ColumnSpan > 128 || c.RowSpan < -1 || c.RowSpan > 100000 || c.AlignSelf > GridEnd || c.JustifySelf > GridEnd {
			panic("baseui: invalid grid cell")
		}
		if o.AutoColumnWidth == 0 && max(c.Column, 1)-1+max(c.ColumnSpan, 1) > max(len(o.Columns), 1) {
			panic("baseui: cell exceeds grid columns")
		}
		// Bound placement and implicit row storage like the tree budget.
		if c.RowSpan == -1 {
			rowBudget += max(1, len(o.Rows))
		} else {
			rowBudget += max(1, c.RowSpan)
		}
		if rowBudget > 100000 {
			panic("baseui: grid row budget exceeded")
		}
		children[i] = c.Child
		spec.cells[i].Child = nil
	}
	e := Column(id, children...).Gap(0).Role("group")
	e.grid = spec
	return e
}

type gridSlot struct {
	column, row, width, height int
}

type gridMask [2]uint64

func occupiedColumns(x, w int) gridMask {
	var mask gridMask
	for i := range mask {
		start, end := max(0, x-i*64), min(64, x+w-i*64)
		if end > start {
			mask[i] = (uint64(1)<<(end-start) - 1) << start
		}
	}
	return mask
}

func gridPlacement(e *Element, columns int) ([]gridSlot, int) {
	slots := make([]gridSlot, len(e.children))
	nrows := len(e.grid.Rows)
	used := make([]gridMask, 0, max(nrows, (len(e.children)+columns-1)/columns))
	// Reserve explicit positions first. Automatic placements never move the
	// cursor backwards, even with preceding row spans.
	cursorX, cursorY := 0, 0
	var rowCursors map[int]gridSlot
	for _, explicit := range []bool{true, false} {
		for i, c := range e.grid.cells {
			child := e.children[i]
			if (c.Row > 0 && c.Column > 0) != explicit || child.hidden || overlay(child) || isAbsolute(child) || child.toast != nil && !child.toast.active {
				continue
			}
			x, y := cursorX, cursorY
			if c.Row > 0 {
				y = c.Row - 1
				x = 0
				if c.Column == 0 {
					if cursor, ok := rowCursors[c.Row]; ok {
						x, y = cursor.column, cursor.row
					}
				}
			}
			if c.Column > 0 {
				col := min(columns-1, c.Column-1)
				if c.Row == 0 && col < x {
					y++
				}
				x = col
			}
			w := min(columns, max(c.ColumnSpan, 1))
			if c.ColumnSpan == -1 {
				w = columns
			}
			if c.Column > 0 {
				w = min(w, columns-x)
			}
			for {
				if x+w > columns {
					x = 0
					y++
				}
				h := max(c.RowSpan, 1)
				if c.RowSpan == -1 {
					h = max(1, len(e.grid.Rows)-y)
				}
				mask := occupiedColumns(x, w)
				free := true
				if !explicit {
					for j := y; j < min(y+h, len(used)); j++ {
						if used[j][0]&mask[0] != 0 || used[j][1]&mask[1] != 0 {
							free = false
							break
						}
					}
				}
				if free {
					slots[i] = gridSlot{x, y, w, h}
					nrows = max(nrows, y+h)
					for len(used) < nrows {
						used = append(used, gridMask{})
					}
					for j := y; j < y+h; j++ {
						used[j][0] |= mask[0]
						used[j][1] |= mask[1]
					}
					if c.Row == 0 {
						cursorX, cursorY = x+w, y
					} else if c.Column == 0 {
						if rowCursors == nil {
							rowCursors = make(map[int]gridSlot)
						}
						rowCursors[c.Row] = gridSlot{column: x + w, row: y}
					}
					break
				}
				if c.Column > 0 {
					y++
				} else {
					x++
				}
			}
		}
	}
	return slots, nrows
}

type gridTrack struct {
	Track
	start float64
}

func axisTracks(options []Track, n int, implicit Track) []gridTrack {
	tracks := make([]gridTrack, n)
	for i := range tracks {
		tracks[i].Track = implicit
		if i < len(options) {
			tracks[i].Track = options[i]
		}
	}
	return tracks
}

func (t gridTrack) contentWeight(natural bool) float64 {
	if t.fixed {
		return 0
	}
	if t.weight == 0 {
		return 1
	}
	if t.content || natural {
		return t.weight
	}
	return 0
}

// Grow only tracks that participate in intrinsic sizing. Resolve single
// children before spans so an existing track minimum counts just once.
func growGridTracks(tracks []gridTrack, required, gap float64, natural bool) {
	if len(tracks) == 1 {
		if tracks[0].contentWeight(natural) > 0 {
			tracks[0].size = max(tracks[0].size, required)
		}
		return
	}
	shareGridSpace(tracks, required-gap*float64(len(tracks)-1), true, natural)
}

// Start by sharing space proportionally. Tracks below their floor freeze
// at that floor. Redistribute until no more tracks are frozen.
func shareGridSpace(tracks []gridTrack, space float64, intrinsic, natural bool) {
	if space <= 0 {
		return
	}
	// Normalize before summing. Valid finite factors may be tiny enough for
	// space/weight to overflow, or large enough for the total to overflow.
	scale := 0.
	for _, t := range tracks {
		w := t.weight
		if intrinsic {
			w = t.contentWeight(natural)
		}
		scale = max(w, scale)
	}
	if scale == 0 {
		return
	}
	fraction := math.Inf(1)
	for {
		left, weight := space, 0.
		for _, t := range tracks {
			w := t.weight
			if intrinsic {
				w = t.contentWeight(natural)
			}
			w /= scale
			if w == 0 || t.size > fraction*w {
				left -= t.size
			} else {
				weight += w
			}
		}
		if left <= 0 || weight == 0 {
			return
		}
		next := left / weight
		if next >= fraction {
			break
		}
		fraction = next
	}
	for i, t := range tracks {
		w := t.weight
		if intrinsic {
			w = t.contentWeight(natural)
		}
		if w > 0 {
			tracks[i].size = max(t.size, fraction*(w/scale))
		}
	}
}

func resolveGridTracks(tracks []gridTrack, space, gap float64) float64 {
	shareGridSpace(tracks, space-float64(max(0, len(tracks)-1))*gap, false, false)
	pos := 0.
	for i, t := range tracks {
		if i > 0 {
			pos += gap
		}
		tracks[i].start = pos
		pos += t.size
	}
	return pos
}

func gridExtent(tracks []gridTrack, at, count int) float64 {
	end := tracks[at+count-1]
	return end.start + end.size - tracks[at].start
}

type gridLayout struct {
	slots         []gridSlot
	columns, rows []gridTrack
	width, height float64
}

func (s *Surface) gridLayout(e *Element, width, height float64, naturalHeight bool) gridLayout {
	o := e.grid
	ncols := max(len(o.Columns), 1)
	if o.AutoColumnWidth > 0 {
		ncols = int(min(128, max(1, math.Floor((width+o.ColumnGap)/(o.AutoColumnWidth+o.ColumnGap)))))
	}
	slots, nrows := gridPlacement(e, ncols)
	cols := axisTracks(o.Columns, ncols, Fr(1))
	rows := axisTracks(o.Rows, nrows, FitContent())
	for _, span := range []bool{false, true} {
		for i, p := range slots {
			if p.width == 0 || (p.width > 1) != span {
				continue
			}
			list := cols[p.column : p.column+p.width]
			intrinsic, fitted := false, false
			for _, t := range list {
				intrinsic = intrinsic || t.contentWeight(false) > 0
				fitted = fitted || !t.fixed && t.weight == 0
			}
			if !intrinsic {
				continue
			}
			c := e.children[i]
			w, _ := s.measure(c, width)
			if !fitted && c.kind == TextKind && c.wrap && c.width == 0 {
				w = 0
				text := s.textSurface(c)
				for word := range strings.FieldsSeq(c.text) {
					w = max(w, text.textWidth(word))
				}
				if c.boxLayout != nil {
					w = max(w, c.boxLayout.MinWidth)
				}
			}
			growGridTracks(list, w, o.ColumnGap, false)
		}
	}
	w := resolveGridTracks(cols, width, o.ColumnGap)
	for _, span := range []bool{false, true} {
		for i, p := range slots {
			if p.height == 0 || (p.height > 1) != span {
				continue
			}
			_, h := s.measure(e.children[i], gridExtent(cols, p.column, p.width))
			growGridTracks(rows[p.row:p.row+p.height], h, o.RowGap, naturalHeight)
		}
	}
	h := resolveGridTracks(rows, height, o.RowGap)
	return gridLayout{slots, cols, rows, w, h}
}

func (s *Surface) measureGrid(e *Element, width float64) (float64, float64) {
	g := s.gridLayout(e, max(0, width-horizontalPadding(e)), max(0, e.height-verticalPadding(e)), e.height == 0)
	w, h := e.width, e.height
	if w == 0 {
		w = g.width + horizontalPadding(e)
	}
	if h == 0 {
		h = g.height + verticalPadding(e)
	}
	return w, h
}

func alignGridCell(space, natural, explicit float64, self, parent GridAlignment) (offset, size float64) {
	if self == GridInherit {
		self = parent
	}
	if self <= GridStretch && explicit == 0 {
		return 0, space
	}
	size = min(natural, space)
	switch self {
	case GridCenter:
		offset = (space - size) / 2
	case GridEnd:
		offset = space - size
	}
	return offset, size
}

func (s *Surface) layoutGrid(e *Element, inner, clip Rect, disabled bool, modal string, rtl bool) {
	g := s.gridLayout(e, inner.W, inner.H, e.height == 0)
	for i, p := range g.slots {
		if p.width == 0 {
			continue
		}
		child, cell := e.children[i], e.grid.cells[i]
		cellW, cellH := gridExtent(g.columns, p.column, p.width), gridExtent(g.rows, p.row, p.height)
		w, h := s.measure(child, cellW)
		x, w := alignGridCell(cellW, w, child.width, cell.JustifySelf, e.grid.JustifyItems)
		y, h := alignGridCell(cellH, h, child.height, cell.AlignSelf, e.grid.AlignItems)
		x += g.columns[p.column].start
		y += g.rows[p.row].start
		if rtl {
			x = inner.W - x - w
		}
		s.layout(child, Rect{inner.X + x, inner.Y + y, w, h}, clip, disabled, modal, e.id)
	}
}
