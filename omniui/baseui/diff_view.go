package baseui

import (
	"fmt"
	"image/color"
	"slices"
	"strconv"
	"strings"

	"github.com/herlanai/omnigo/omniui/baseui/internal/diff"
)

// DiffHunk uses zero-based, half-open line ranges. Line endings are preserved.
type DiffHunk struct{ OldStart, OldEnd, NewStart, NewEnd int }

// DiffToolbarIcons opts individual toolbar actions into compact icon buttons.
// Nil sources retain their existing text controls; icon catalogs stay optional.
type DiffToolbarIcons struct{ Previous, Next, Layout, Revert, Undo IconSource }

type diffVersion struct {
	text    string
	current int
}

// DiffState is UI-goroutine confined. SetText invalidates the computed diff.
// Large comparisons fall back to a coarse replacement when budgets are exhausted.
type DiffState struct {
	ToolbarIcons         *DiffToolbarIcons
	OldGutter, NewGutter *LineGutter
	ScrollMarks          []ScrollMark
	HideOverview         bool
	Old, New             string
	FontFamily           string
	FontSize             float64
	Unified              bool
	Current              int
	Scroll               ScrollState
	oldText, newText     string
	ready                bool
	oldLines, newLines   []string
	hunks                []DiffHunk
	rows                 []diff.Row
	unifiedRows          []diff.Row
	undo, redo           []diffVersion
	coarse               bool
	metrics              diffMetrics
	overview             diffOverview
}

func (s *DiffState) SetText(old, next string) {
	s.Old, s.New = old, next
	s.undo, s.redo = nil, nil
	s.oldText, s.newText = "", ""
	s.oldLines, s.newLines = nil, nil
	s.hunks, s.rows, s.unifiedRows = nil, nil, nil
	s.metrics = diffMetrics{}
	s.overview = diffOverview{}
	s.Current = 0
	s.Scroll = ScrollState{}
	s.ready = false
}
func (s *DiffState) compute() {
	if s.ready && s.oldText == s.Old && s.newText == s.New {
		return
	}
	if s.ready {
		// Direct assignment of the public inputs starts a new comparison.
		s.undo, s.redo = nil, nil
	}
	s.metrics = diffMetrics{}
	s.overview = diffOverview{}
	s.oldText, s.newText, s.ready = s.Old, s.New, true
	result := diff.Compare(s.Old, s.New)
	s.oldLines, s.newLines = result.OldLines, result.NewLines
	s.hunks = make([]DiffHunk, len(result.Hunks))
	for i, h := range result.Hunks {
		s.hunks[i] = DiffHunk{h.OldStart, h.OldEnd, h.NewStart, h.NewEnd}
	}
	s.rows = result.Rows
	s.coarse = result.Coarse
	s.unifiedRows = nil
	s.Current = max(0, min(s.Current, len(s.hunks)-1))
}
func (s *DiffState) Hunks() []DiffHunk { s.compute(); return append([]DiffHunk(nil), s.hunks...) }

// Coarse reports whether an unmatched interior exceeded the exact diff budgets.
func (s *DiffState) Coarse() bool { s.compute(); return s.coarse }

// Revert restores one new-side hunk from the old text, retaining exact line endings.
func (s *DiffState) Revert(index int) bool {
	return s.RevertHunks(index)
}

// RevertHunks restores the selected zero-based hunk indices in one undo step.
// Indices refer to the same comparison. Empty, repeated or invalid indices
// return false without changing the document or either history stack.
func (s *DiffState) RevertHunks(indices ...int) bool {
	s.compute()
	if len(indices) == 0 || len(indices) > len(s.hunks) {
		return false
	}
	ordered := slices.Clone(indices)
	slices.Sort(ordered)
	for i, index := range ordered {
		if index < 0 || index >= len(s.hunks) || i > 0 && ordered[i-1] == index {
			return false
		}
	}
	next := s.Old
	if len(ordered) != len(s.hunks) {
		var out strings.Builder
		out.Grow(len(s.New))
		write := func(lines []string) {
			for _, line := range lines {
				out.WriteString(line)
			}
		}
		at := 0
		for _, index := range ordered {
			h := s.hunks[index]
			write(s.newLines[at:h.NewStart])
			write(s.oldLines[h.OldStart:h.OldEnd])
			at = h.NewEnd
		}
		write(s.newLines[at:])
		next = out.String()
	}
	s.undo = append(s.undo, diffVersion{s.New, s.Current})
	if len(s.undo) > 100 {
		s.undo[0] = diffVersion{}
		s.undo = s.undo[1:]
	}
	s.redo = nil
	s.New, s.ready = next, false
	s.compute()
	return true
}

func (s *DiffState) restore(from, to *[]diffVersion) bool {
	s.compute()
	n := len(*from)
	if n == 0 {
		return false
	}
	*to = append(*to, diffVersion{s.New, s.Current})
	entry := (*from)[n-1]
	(*from)[n-1] = diffVersion{}
	*from = (*from)[:n-1]
	s.New, s.Current, s.ready = entry.text, entry.current, false
	s.compute()
	return true
}

func (s *DiffState) Undo() bool { return s.restore(&s.undo, &s.redo) }
func (s *DiffState) Redo() bool { return s.restore(&s.redo, &s.undo) }
func (s *DiffState) rowHeight() float64 {
	if finite(s.FontSize) && s.FontSize >= 6 && s.FontSize <= 96 {
		return max(18, s.FontSize*1.8)
	}
	return 24
}

type diffMetrics struct {
	family                    string
	fontSize, ascent, advance float64
	gutter, textWidth         float64
}

func diffLine(line string) string {
	return strings.ReplaceAll(strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r"), "\t", "    ")
}

// Measure once per document and font. Horizontal scrolling moves the text in
// both panes by the same offset and never moves either line-number gutter.
func (s *DiffState) measureDiff() diffMetrics {
	size := s.FontSize
	if !finite(size) || size < 6 || size > 96 {
		size = 12
	}
	if s.metrics.fontSize == size && s.metrics.family == s.FontFamily {
		return s.metrics
	}
	face := codeMeasureFace{Face: terminalFontFace(s.FontFamily, false, false, size)}
	defer face.Close()
	advance := float64(face.measureString("M")) / 64
	digits := max(4, len(strconv.Itoa(max(len(s.oldLines), len(s.newLines)))))
	m := diffMetrics{family: s.FontFamily, fontSize: size, advance: advance, ascent: float64(face.Metrics().Ascent) / 64, gutter: 16 + advance*float64(digits+3)}
	for _, lines := range [][]string{s.oldLines, s.newLines} {
		for _, line := range lines {
			text := diffLine(line)
			m.textWidth = max(m.textWidth, float64(face.measureString(text))/64)
		}
	}
	s.metrics = m
	return m
}

func (s *DiffState) layoutRows() []diff.Row {
	if !s.Unified {
		return s.rows
	}
	if s.unifiedRows == nil {
		mapped := make([]diff.Row, 0, len(s.rows))
		for _, r := range s.rows {
			if r.Old >= 0 && r.New >= 0 && s.oldLines[r.Old] != s.newLines[r.New] {
				mapped = append(mapped, diff.Row{Old: r.Old, New: -1}, diff.Row{Old: -1, New: r.New})
			} else {
				mapped = append(mapped, r)
			}
		}
		s.unifiedRows = mapped
	}
	return s.unifiedRows
}

// ToggleLayout keeps the first visible source line and its fractional offset.
func (s *DiffState) ToggleLayout() {
	s.compute()
	rows := s.layoutRows()
	height := s.rowHeight()
	i := int(s.Scroll.Y / height)
	s.Unified = !s.Unified
	if i < 0 || i >= len(rows) {
		s.Scroll.Y = 0
		return
	}
	top := rows[i]
	for j, r := range s.layoutRows() {
		if top.Old >= 0 && top.Old == r.Old || top.Old < 0 && top.New == r.New {
			s.Scroll.Y += float64(j-i) * height
			return
		}
	}
}

func (h DiffHunk) contains(r diff.Row) bool {
	return r.Old >= h.OldStart && r.Old < h.OldEnd || r.New >= h.NewStart && r.New < h.NewEnd
}

func (s *DiffState) move(delta int) {
	s.compute()
	if len(s.hunks) == 0 {
		return
	}
	s.Current = (s.Current + delta + len(s.hunks)) % len(s.hunks)
	s.Scroll.Y = float64(s.indexRows().starts[s.Current]) * s.rowHeight()
}

// DiffReview displays an immutable comparison with active hunk navigation.
func DiffReview(id string, s *DiffState, height float64) *Element {
	return diffView(id, s, height, nil, true)
}

// DiffView paints visible lines only. Both sides share a scroll viewport and line grid.
// Changes are made through explicit revert and history actions.
func DiffView(id string, s *DiffState, height float64, onChange func(string)) *Element {
	return diffView(id, s, height, onChange, false)
}
func diffView(id string, s *DiffState, height float64, onChange func(string), readOnly bool) *Element {
	if s == nil {
		panic("baseui: nil diff state")
	}
	if !finite(height) || height <= 0 {
		height = 280
	}
	s.compute()
	changed := func() {
		if onChange != nil {
			onChange(s.New)
		}
	}
	icons := DiffToolbarIcons{}
	if s.ToolbarIcons != nil {
		icons = *s.ToolbarIcons
	}
	action := func(key, label string, icon IconSource, variant Variant, disabled bool, run func()) *Element {
		if icon == nil {
			return Button(key, label, run).Variant(variant).Disabled(disabled)
		}
		button := IconButton(key, label, icon, run).Width(32).Height(32).CornerRadius(6).Variant(Ghost).Disabled(disabled)
		button.iconOptions.Size = 18
		return Column(key+"/with-tooltip", button, Tooltip(key+"/tooltip", key, label)).Width(32).Height(32).Gap(0)
	}
	toolbar := Row(id+"/actions",
		action(id+"/previous", "Previous", icons.Previous, Outline, len(s.hunks) == 0, func() { s.move(-1) }),
		action(id+"/next", "Next", icons.Next, Outline, len(s.hunks) == 0, func() { s.move(1) }),
		action(id+"/layout", "Unified / split", icons.Layout, Ghost, false, s.ToggleLayout),
		action(id+"/revert", "Revert hunk", icons.Revert, Outline, readOnly || len(s.hunks) == 0, func() {
			if s.Revert(s.Current) {
				changed()
			}
		}),
		action(id+"/undo", "Undo", icons.Undo, Ghost, readOnly || len(s.undo) == 0, func() {
			if s.Undo() {
				changed()
			}
		}),
		action(id+"/redo", "Redo", nil, Ghost, readOnly || len(s.redo) == 0, func() {
			if s.Redo() {
				changed()
			}
		}))

	// Wrap the actions so narrow native windows preserve every action.
	toolbar.Wrap(true).Gap(6)
	rows := s.layoutRows()
	a, b := s.oldLines, s.newLines
	unified := s.Unified
	var current DiffHunk
	if s.Current >= 0 && s.Current < len(s.hunks) {
		current = s.hunks[s.Current]
	}
	rowHeight := s.rowHeight()
	m := s.measureDiff()
	oldGutter, newGutter := s.OldGutter.snapshot(), s.NewGutter.snapshot()
	extra := 0.
	if oldGutter != nil || newGutter != nil {
		extra = lineGutterWidth
		if unified && oldGutter != nil && newGutter != nil {
			extra *= 2
		}
		m.gutter += extra
	}
	canvas := Canvas(id+"/lines", "Line differences", func(p *Painter, r Rect) {
		theme := p.Theme()
		offset := s.Scroll.X
		r.X += offset
		r.W -= s.Scroll.maxX
		start := max(0, int(s.Scroll.Y/rowHeight))
		end := min(len(rows), start+int(height/rowHeight)+3)
		for i := start; i < end; i++ {
			row := rows[i]
			y := r.Y + float64(i)*rowHeight
			different := row.Old < 0 || row.New < 0 || (a[row.Old] != b[row.New])
			cell := func(x, w float64, number int, lines []string, sign string) {
				box := Rect{X: x, Y: y, W: w, H: rowHeight}
				if different {
					c := color.NRGBA{R: 254, G: 226, B: 226, A: 255}
					if sign == "+" {
						c = color.NRGBA{R: 220, G: 252, B: 231, A: 255}
					}
					if theme.Background.R < 128 {
						c = color.NRGBA{R: 69, G: 26, B: 26, A: 255}
						if sign == "+" {
							c = color.NRGBA{R: 20, G: 55, B: 38, A: 255}
						}
					}
					p.Fill(box, c, 0)
					if current.contains(row) {
						p.Fill(Rect{X: x, Y: y, W: 3, H: rowHeight}, theme.Focus, 0)
					}
				}
				if number < 0 {
					return
				}
				text := diffLine(lines[number])
				baseline := y + (rowHeight-m.fontSize)/2 + m.ascent
				p.Clipped(box).WithMonospaceFont(m.family, false, false, m.fontSize, func(q *Painter) {
					q.Text(x+extra+8, baseline, fmt.Sprintf("%s %4d", sign, number+1), theme.Muted)
					if w <= m.gutter {
						return
					}
					content := Rect{X: x + m.gutter, Y: y, W: w - m.gutter, H: rowHeight}
					q.Clipped(content).Text(content.X-offset, baseline, text, theme.Text)
				})
			}
			if unified {
				if row.New >= 0 {
					sign := " "
					if different {
						sign = "+"
					}
					cell(r.X, r.W, row.New, b, sign)
				} else {
					cell(r.X, r.W, row.Old, a, "-")
				}
			} else {
				w := (r.W - 12) / 2
				left, right := " ", " "
				if different {
					left, right = "-", "+"
				}
				cell(r.X, w, row.Old, a, left)
				cell(r.X+w+12, w, row.New, b, right)
			}
		}
	}).Height(max(rowHeight, float64(len(rows))*rowHeight))

	canvas.measureContent = func(width float64) (float64, float64) {
		pane := width
		if !unified {
			pane = max(0, (width-12)/2)
		}
		return width + max(0, m.textWidth+m.gutter+8-pane), canvas.height
	}
	summary := fmt.Sprintf("%d changes · old / new", len(s.hunks))
	if s.coarse {
		summary += " · coarse comparison"
	}
	scroll := ScrollArea(id+"/scroll", &s.Scroll, canvas).HorizontalScroll(true).Height(height).ScrollMarks(s.ScrollMarks)
	if !s.HideOverview && len(s.hunks) != 0 {
		marks := s.indexRows().marks
		if scroll.scrollDecor == nil {
			scroll.scrollDecor = &scrollDecorations{marks: marks}
		} else {
			scroll.scrollDecor.marks = append(marks[:len(marks):len(marks)], scroll.scrollDecor.marks...)
		}
	}
	if extra > 0 {
		scroll.lineGutter(func(g gutterLayout) {
			x, width := g.viewport.X, g.viewport.W
			if !unified {
				width = max(0, (width-12)/2)
			}
			right := x + width + 12
			if unified {
				right = x + extra - lineGutterWidth
			}
			g.rows(0, rowHeight, len(rows), func(i int, y float64) {
				w := min(lineGutterWidth, width)
				g.cell(oldGutter, "old", rows[i].Old, Rect{x, y, w, rowHeight})
				g.cell(newGutter, "new", rows[i].New, Rect{right, y, w, rowHeight})
			})
		})
	}
	return Column(id, toolbar, Text(id+"/summary", summary).Muted(true), scroll)
}

// Use the actual row alignment, including missing sides, unified replacements
// and coarse ranges. The same index drives navigation and the overview.
type diffOverview struct {
	unified bool
	starts  []int
	marks   []ScrollMark
}

func (s *DiffState) indexRows() diffOverview {
	if s.overview.starts != nil && s.overview.unified == s.Unified {
		return s.overview
	}
	rows := s.layoutRows()
	total := float64(max(1, len(rows)))
	index := diffOverview{unified: s.Unified, starts: make([]int, len(s.hunks)), marks: make([]ScrollMark, len(s.hunks))}
	row := 0
	for i, h := range s.hunks {
		for row < len(rows) && !h.contains(rows[row]) {
			row++
		}
		index.starts[i] = row
		for row < len(rows) && h.contains(rows[row]) {
			row++
		}
		c := color.NRGBA{R: 54, G: 135, B: 226, A: 255}
		if h.OldStart == h.OldEnd {
			c = color.NRGBA{R: 20, G: 153, B: 111, A: 255}
		} else if h.NewStart == h.NewEnd {
			c = color.NRGBA{R: 223, G: 80, B: 88, A: 255}
		}
		index.marks[i] = ScrollMark{Start: float64(index.starts[i]) / total, End: float64(row) / total, Color: c}
	}
	s.overview = index
	return index
}
