package terminal

// reflowMain rebuilds logical soft-wrapped lines while preserving cell styles,
// graphemes and a logical cursor position. Alternate-screen grids intentionally
// use fixed-cell resize instead, as full-screen applications redraw them.
func (s *Screen) reflowMain(cells []Cell, cursorX, cursorY int, pending bool, columns, rows int) ([]Cell, int, int, bool) {
	old := append([][]Cell(nil), s.history...)
	used := min(s.rows, max(1, cursorY+1))
	for y := s.rows - 1; y >= used; y-- {
		for _, c := range cells[y*s.columns : (y+1)*s.columns] {
			if c.Rune != ' ' && c.Rune != 0 || c.Combining != "" || c.Background.A != 0 {
				used = y + 1
				break
			}
		}
		if used > y {
			break
		}
	}
	for y := 0; y < used; y++ {
		old = append(old, cells[y*s.columns:(y+1)*s.columns])
	}
	cursorRow := len(s.history) + cursorY
	blankRow := func() []Cell {
		row := make([]Cell, columns)
		for i := range row {
			row[i].Rune = ' '
		}
		return row
	}
	var output [][]Cell
	newX, newY, newWrap := 0, 0, false
	for from := 0; from < len(old); {
		var logical []Cell
		cursorOffset := -1
		logicalWidth := 0
		to := from
		for ; to < len(old); to++ {
			row := old[to]
			wrapped := len(row) > 0 && row[len(row)-1].SoftWrapped
			end := len(row)
			if !wrapped {
				for end > 0 {
					c := row[end-1]
					if c.Width > 0 || c.Continuation || c.Combining != "" || c.Background.A != 0 || (c.Rune != ' ' && c.Rune != 0) {
						break
					}
					end--
				}
			}
			if to == cursorRow {
				at := cursorX
				if pending {
					at++
				}
				end = max(end, min(at, len(row)))
				cursorOffset = logicalWidth + at
			}
			for x := 0; x < end; x++ {
				c := row[x]
				if c.Continuation || c.WrapPadding {
					continue
				}
				c.SoftWrapped = false
				c.WrapPadding = false
				w := max(1, c.Width)
				if w > columns {
					c.Rune = '\ufffd'
					c.Combining = ""
					c.Width = 1
					w = 1
				}
				logical = append(logical, c)
				logicalWidth += w
			}
			if !wrapped {
				to++
				break
			}
		}
		row := blankRow()
		x, consumed := 0, 0
		cursorFound := false
		markCursor := func() {
			if !cursorFound && cursorOffset == consumed {
				newX, newY, newWrap = x, len(output), x == columns
				if newWrap {
					newX = columns - 1
				}
				cursorFound = true
			}
		}
		for _, c := range logical {
			w := max(1, c.Width)
			if x+w > columns {
				row[columns-1].SoftWrapped = true
				if x < columns {
					row[columns-1].WrapPadding = true
				}
				output = append(output, row)
				row = blankRow()
				x = 0
			}
			markCursor()
			row[x] = c
			if w == 2 {
				tail := c
				tail.Rune = 0
				tail.Combining = ""
				tail.Width = 0
				tail.Continuation = true
				row[x+1] = tail
			}
			x += w
			consumed += w
		}
		markCursor()
		output = append(output, row)
		from = to
	}
	cut := max(0, len(output)-rows)
	limit := min(max(0, s.HistoryLimit), 10000, max(1, 262144/columns))
	s.history = append([][]Cell(nil), output[max(0, cut-limit):cut]...)
	s.historyView = nil
	result := make([]Cell, 0, columns*rows)
	for _, row := range output[cut:] {
		result = append(result, row...)
	}
	for len(result) < columns*rows {
		result = append(result, blankRow()...)
	}
	return result, max(0, min(newX, columns-1)), max(0, min(newY-cut, rows-1)), newWrap
}
