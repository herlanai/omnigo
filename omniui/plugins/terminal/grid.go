package terminal

// grid holds immutable row references for one mounted frame. Feeding a screen
// after exposing its current cells detaches them before the first write.
type grid struct {
	columns, rows int
	history       [][]Cell
	cells         []Cell
}

func (s *Screen) viewGrid(scrollback bool) grid {
	if !s.sharedCells {
		s.viewText = s.VisibleText()
		s.sharedCells = true
	}
	g := grid{columns: s.columns, rows: s.rows, cells: s.cells}
	if scrollback && !s.alternateActive {
		if s.historyView == nil && len(s.history) > 0 {
			s.historyView = append([][]Cell(nil), s.history...)
		}
		g.history = s.historyView
		g.rows += len(g.history)
	}
	return g
}

func (g grid) row(y int) []Cell {
	if y < len(g.history) {
		return g.history[y]
	}
	i := (y - len(g.history)) * g.columns
	return g.cells[i : i+g.columns]
}

func (g grid) at(y, x int) Cell {
	row := g.row(y)
	if x >= len(row) || row[x].Width == 2 && x+1 >= g.columns {
		return Cell{Rune: ' '}
	}
	return row[x]
}
