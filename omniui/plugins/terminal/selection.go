package terminal

import (
	"math"
	"strings"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

// SelectionState belongs to the UI goroutine and survives View rebuilds.
// Selection covers displayed cells; soft-wrapped rows copy as one logical line.
type SelectionState struct {
	// CopyVisibleOnly omits text hidden by SGR 8, including from an
	// existing selection. By default Text returns the raw selection.
	CopyVisibleOnly                bool
	anchorX, anchorY, headX, headY int
	active, dragging               bool
	text, visibleText              string
}

func (s *SelectionState) Text() string {
	if s == nil {
		return ""
	}
	if s.CopyVisibleOnly {
		return s.visibleText
	}
	return s.text
}
func (s *SelectionState) rangeOffsets(columns int) (int, int) {
	a, b := s.anchorY*columns+s.anchorX, s.headY*columns+s.headX
	if a > b {
		a, b = b, a
	}
	return a, b
}
func (s *SelectionState) update(g grid) {
	s.text, s.visibleText = "", ""
	if !s.active || g.rows == 0 {
		return
	}
	s.anchorY = min(max(0, s.anchorY), g.rows-1)
	s.headY = min(max(0, s.headY), g.rows-1)
	s.anchorX = min(s.anchorX, g.columns)
	s.headX = min(s.headX, g.columns)
	a, b := s.rangeOffsets(g.columns)
	if a == b {
		return
	}
	text, concealed := g.selection(a, b, false)
	s.text, s.visibleText = text, text
	if concealed {
		s.visibleText, _ = g.selection(a, b, true)
	}
}

func (g grid) selection(a, b int, visible bool) (string, bool) {
	columns := g.columns
	var out strings.Builder
	out.Grow(b - a)
	concealed := false
	spaces := 0
	for y := a / columns; y <= (b-1)/columns; y++ {
		row := g.row(y)
		lo, hi := max(0, a-y*columns), min(len(row), columns, b-y*columns)
		wrap := len(row) > 0 && row[len(row)-1].SoftWrapped
		for x := lo; x < hi; x++ {
			cell := row[x]
			if cell.Continuation || cell.WrapPadding {
				continue
			}
			if cell.Concealed {
				concealed = true
				if visible {
					continue
				}
			}
			if (cell.Rune == 0 || cell.Rune == ' ') && cell.Combining == "" {
				spaces++
				continue
			}
			for ; spaces > 0; spaces-- {
				out.WriteByte(' ')
			}
			cell.writeTo(&out)
		}
		if !wrap {
			// Trim at logical line ends, including blank cells that
			// moved onto a preceding soft wrap during reflow.
			spaces = 0
			if y < (b-1)/columns {
				out.WriteByte('\n')
			}
		}
	}
	for ; spaces > 0; spaces-- {
		out.WriteByte(' ')
	}
	return out.String(), concealed
}

func (s *SelectionState) pointer(ev ui.PointerEvent, r ui.Rect, advance, height float64, g grid) {
	if ev.Button != 0 || g.rows == 0 {
		return
	}
	x := max(0, min(g.columns, int(math.Round((ev.X-r.X)/advance))))
	y := max(0, min(g.rows-1, int(math.Floor((ev.Y-r.Y)/height))))
	if x > 0 && x < g.columns && g.at(y, x).Continuation {
		x--
	}
	switch ev.Kind {
	case "down":
		if !ev.Shift || !s.active {
			s.anchorX, s.anchorY = x, y
		}
		s.headX, s.headY = x, y
		s.active = true
		s.dragging = true
	case "move":
		if !s.dragging {
			return
		}
		s.headX, s.headY = x, y
	case "up":
		if !s.dragging {
			return
		}
		s.headX, s.headY = x, y
		s.dragging = false
	case "cancel":
		s.dragging = false
	default:
		return
	}
	s.update(g)
}

// SelectAll selects the screen and its bounded scrollback, on the UI goroutine.
func (s *SelectionState) SelectAll(screen *Screen) {
	g := grid{columns: screen.columns, rows: screen.rows, cells: screen.cells}
	if !screen.alternateActive {
		g.history = screen.history
		g.rows += len(g.history)
	}
	s.anchorX, s.anchorY, s.headX, s.headY = 0, 0, g.columns, g.rows-1
	s.active = true
	s.dragging = false
	s.update(g)
}
