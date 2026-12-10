package baseui

import (
	"fmt"
	"image/color"
	"strings"

	"github.com/herlanai/omnigo/omniui/baseui/internal/diff"
)

// DiffHunk uses zero-based, half-open line ranges. Line endings are preserved.
type DiffHunk struct{ OldStart, OldEnd, NewStart, NewEnd int }

// DiffState is UI-goroutine confined. SetText invalidates the computed diff.
// Large comparisons use a bounded coarse replacement instead of quadratic memory.
// DiffToolbarIcons opts individual toolbar actions into compact icon buttons.
// Nil sources retain their existing text controls; icon catalogs stay optional.
type DiffToolbarIcons struct{ Previous, Next, Layout, Revert, Undo IconSource }

type DiffState struct {
	ToolbarIcons       *DiffToolbarIcons
	Old, New           string
	FontFamily         string
	FontSize           float64
	Unified            bool
	Current            int
	Scroll             ScrollState
	oldText, newText   string
	ready              bool
	oldLines, newLines []string
	hunks              []DiffHunk
	rows               []diff.Row
	unifiedRows        []diff.Row
	undo               []string
}

func (s *DiffState) SetText(old, next string) {
	s.Old, s.New = old, next
	s.undo = nil
	s.Current = 0
	s.Scroll = ScrollState{}
	s.ready = false
}
func (s *DiffState) compute() {
	if s.ready && s.oldText == s.Old && s.newText == s.New {
		return
	}
	s.oldText, s.newText, s.ready = s.Old, s.New, true
	result := diff.Compare(s.Old, s.New)
	s.oldLines, s.newLines = result.OldLines, result.NewLines
	s.hunks = make([]DiffHunk, len(result.Hunks))
	for i, h := range result.Hunks {
		s.hunks[i] = DiffHunk{h.OldStart, h.OldEnd, h.NewStart, h.NewEnd}
	}
	s.rows = result.Rows
	s.unifiedRows = nil
	s.Current = max(0, min(s.Current, len(s.hunks)-1))
}
func (s *DiffState) Hunks() []DiffHunk { s.compute(); return append([]DiffHunk(nil), s.hunks...) }

// Revert restores one new-side hunk from the old text, retaining exact line endings.
func (s *DiffState) Revert(index int) bool {
	s.compute()
	if index < 0 || index >= len(s.hunks) {
		return false
	}
	h := s.hunks[index]
	s.undo = append(s.undo, s.New)
	if len(s.undo) > 100 {
		s.undo = s.undo[1:]
	}
	s.New = strings.Join(s.newLines[:h.NewStart], "") + strings.Join(s.oldLines[h.OldStart:h.OldEnd], "") + strings.Join(s.newLines[h.NewEnd:], "")
	s.compute()
	return true
}
func (s *DiffState) Undo() bool {
	if len(s.undo) == 0 {
		return false
	}
	s.New = s.undo[len(s.undo)-1]
	s.undo = s.undo[:len(s.undo)-1]
	s.compute()
	return true
}
func (s *DiffState) rowHeight() float64 {
	if s.FontSize > 0 {
		return max(18, s.FontSize*1.8)
	}
	return 24
}
func (s *DiffState) move(delta int) {
	s.compute()
	if len(s.hunks) == 0 {
		return
	}
	s.Current = (s.Current + delta + len(s.hunks)) % len(s.hunks)
	h := s.hunks[s.Current]
	line := 0
	for _, r := range s.rows {
		if r.Old == h.OldStart || r.New == h.NewStart {
			break
		}
		line++
		if s.Unified && r.Old >= 0 && r.New >= 0 && s.oldLines[r.Old] != s.newLines[r.New] {
			line++
		}
	}
	s.Scroll.Y = float64(line) * s.rowHeight()
}

// DiffView paints visible lines only. Both sides share a scroll viewport and line grid.
// It is a read-only comparison; changes are made through explicit revert actions.
// DiffReview displays an immutable comparison with active hunk navigation.
func DiffReview(id string, s *DiffState, height float64) *Element {
	return diffView(id, s, height, nil, true)
}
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
		action(id+"/layout", "Unified / split", icons.Layout, Ghost, false, func() { s.Unified = !s.Unified; s.Scroll.Y = 0 }),
		action(id+"/revert", "Revert hunk", icons.Revert, Outline, readOnly || len(s.hunks) == 0, func() {
			if s.Revert(s.Current) {
				changed()
			}
		}),
		action(id+"/undo", "Undo", icons.Undo, Ghost, readOnly || len(s.undo) == 0, func() {
			if s.Undo() {
				changed()
			}
		}))

	// Wrap the actions so narrow native windows preserve every action.
	toolbar.Wrap(true).Gap(6)
	rows := s.rows
	a, b := s.oldLines, s.newLines
	unified := s.Unified
	if unified {
		if s.unifiedRows == nil {
			mapped := make([]diff.Row, 0, len(s.rows))
			for _, r := range s.rows {
				if r.Old >= 0 && r.New >= 0 && a[r.Old] != b[r.New] {
					mapped = append(mapped, diff.Row{Old: r.Old, New: -1}, diff.Row{Old: -1, New: r.New})
				} else {
					mapped = append(mapped, r)
				}
			}
			s.unifiedRows = mapped
		}
		rows = s.unifiedRows
	}
	rowHeight := s.rowHeight()
	fontSize := s.FontSize
	if fontSize <= 0 {
		fontSize = 12
	}
	_, _, ascent := MonospaceFamilyMetrics(s.FontFamily, fontSize)
	canvas := Canvas(id+"/lines", "Line differences", func(p *Painter, r Rect) {
		theme := p.Theme()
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
				}
				if number < 0 {
					return
				}
				text := strings.TrimRight(lines[number], "\r\n")
				c := theme.Text

				q := *p
				q.clip = intersect(p.clip, box)
				q.MonospaceText(x+8, y+(rowHeight-fontSize)/2+ascent, fmt.Sprintf("%s %4d  %s", sign, number+1, text), s.FontFamily, false, fontSize, c)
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

	return Column(id, toolbar, Text(id+"/summary", fmt.Sprintf("%d changes · old / new", len(s.hunks))).Muted(true), ScrollArea(id+"/scroll", &s.Scroll, canvas).HorizontalScroll(true).Height(height))
}
