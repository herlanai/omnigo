package terminal

import (
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"math"
	"strings"
)

// SelectionState belongs to the UI goroutine and survives View rebuilds.
// Selection covers displayed cells; soft-wrapped rows copy as one logical line.
type SelectionState struct {
	anchorX, anchorY, headX, headY int
	active, dragging               bool
	text                           string
}

func (s *SelectionState) Text() string {
	if s == nil {
		return ""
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
func (s *SelectionState) update(rows [][]Cell, columns int) {
	s.text = ""
	if !s.active || len(rows) == 0 {
		return
	}
	s.anchorY = min(max(0, s.anchorY), len(rows)-1)
	s.headY = min(max(0, s.headY), len(rows)-1)
	s.anchorX = min(s.anchorX, columns)
	s.headX = min(s.headX, columns)
	a, b := s.rangeOffsets(columns)
	if a == b {
		return
	}
	var out strings.Builder
	for y := a / columns; y <= min((b-1)/columns, len(rows)-1); y++ {
		lo, hi := max(0, a-y*columns), min(columns, b-y*columns)
		var line strings.Builder
		for x := lo; x < hi && x < len(rows[y]); x++ {
			if !rows[y][x].Continuation && !rows[y][x].WrapPadding {
				line.WriteString(rows[y][x].Text())
			}
		}
		if y > a/columns && (len(rows[y-1]) == 0 || !rows[y-1][len(rows[y-1])-1].SoftWrapped) {
			out.WriteByte('\n')
		}
		if len(rows[y]) > 0 && rows[y][len(rows[y])-1].SoftWrapped {
			out.WriteString(line.String())
		} else {
			out.WriteString(strings.TrimRight(line.String(), " "))
		}
	}
	s.text = out.String()
}
func (s *SelectionState) pointer(ev ui.PointerEvent, r ui.Rect, advance, height float64, rows [][]Cell, columns int) {
	if ev.Button != 0 || len(rows) == 0 {
		return
	}
	x := max(0, min(columns, int(math.Round((ev.X-r.X)/advance))))
	y := max(0, min(len(rows)-1, int(math.Floor((ev.Y-r.Y)/height))))
	if x < len(rows[y]) && rows[y][x].Continuation {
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
	s.update(rows, columns)
}

// SelectAll selects the screen and its bounded scrollback, on the UI goroutine.
func (s *SelectionState) SelectAll(screen *Screen) {
	columns, rows := screen.Size()
	cells := screen.Cells()
	var all [][]Cell
	if !screen.alternateActive {
		all = append(all, screen.history...)
	}
	for y := 0; y < rows; y++ {
		all = append(all, cells[y*columns:(y+1)*columns])
	}
	s.anchorX, s.anchorY, s.headX, s.headY = 0, 0, columns, len(all)-1
	s.active = true
	s.dragging = false
	s.update(all, columns)
}
