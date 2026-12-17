package terminal

import (
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"image/color"
	"math"
	"time"
)

type ViewOptions struct {
	// Background and Foreground override default terminal colors; escape-sequence colors retain priority.
	Background, Foreground *color.NRGBA

	// InputBuffer is persistent UI-owned IME preedit state; committed text goes only to OnInput.
	InputBuffer *ui.TextBuffer
	Selection   *SelectionState
	ScrollState *ui.ScrollState
	FontSize    float64
	FontFamily  string
	OnInput     func([]byte)
}

// keySequences maps named keys to the byte sequences terminals expect.
// Read-only after init, so concurrent key events can share one instance.
var keySequences = map[string]string{"Enter": "\r", "Tab": "\t", "Backspace": "\x7f", "Escape": "\x1b", "Up": "\x1b[A", "Down": "\x1b[B", "Right": "\x1b[C", "Left": "\x1b[D", "Home": "\x1b[H", "End": "\x1b[F", "Delete": "\x1b[3~", "PageUp": "\x1b[5~", "PageDown": "\x1b[6~"}

// View snapshots the screen for native Go painting. Bind OnInput to a writer
// owned by the application; Feed must receive PTY output through UI dispatch.
func View(id string, screen *Screen, o ViewOptions) *ui.Element {
	if screen == nil {
		panic("terminal: nil screen")
	}
	if o.FontSize == 0 {
		o.FontSize = 13
	}
	advance, height, baseline := ui.MonospaceFamilyMetrics(o.FontFamily, o.FontSize)
	if advance == 0 {
		panic("terminal: invalid font size")
	}
	applicationCursor, bracketedPaste := screen.applicationCursor, screen.bracketedPaste
	columns, rows := screen.Size()
	cells := screen.Cells()
	cx, cy, cursor := screen.Cursor()
	cursorShape, cursorBlink := screen.CursorStyle()
	const blinkInterval = 600 * time.Millisecond
	viewportRows := rows
	var history [][]Cell
	if o.ScrollState != nil && !screen.alternateActive {
		if screen.historyView == nil && len(screen.history) > 0 {
			screen.historyView = append([][]Cell(nil), screen.history...)
		}
		history = screen.historyView
		cy += len(history)
	}
	rows += len(history)
	rowAt := func(y int) []Cell {
		if y < len(history) {
			return history[y]
		}
		y -= len(history)
		return cells[y*columns : (y+1)*columns]
	}
	// Selection only needs row references while copying or handling a pointer;
	// idle frames do not allocate a 10,000-row reference array.
	selectionRows := func() [][]Cell {
		result := make([][]Cell, rows)
		for y := range result {
			result[y] = rowAt(y)
		}
		return result
	}
	if o.Selection != nil && o.Selection.active {
		o.Selection.update(selectionRows(), columns)
	}

	cellAt := func(y, x int) Cell {
		row := rowAt(y)
		if x >= len(row) {
			return Cell{Rune: ' '}
		}
		c := row[x]
		if c.Width == 2 && x+1 >= columns {
			return Cell{Rune: ' '}
		}
		return c
	}

	e := ui.Canvas(id, "Terminal screen", func(p *ui.Painter, r ui.Rect) {
		background, foreground := p.Theme().Surface, p.Theme().Text
		if o.Background != nil {
			background = *o.Background
		}
		if o.Foreground != nil {
			foreground = *o.Foreground
		}
		p.Fill(r, background, 0)
		clip := p.Clip()
		first := max(0, int(math.Floor((clip.Y-r.Y)/height)))
		last := min(rows, int(math.Ceil((clip.Y+clip.H-r.Y)/height)))
		for y := first; y < last; y++ {
			for x := 0; x < columns; {
				cell := cellAt(y, x)
				if cell.Continuation {
					x++
					continue
				}
				fg, bg := terminalColors(cell, foreground, background)
				end := x + max(1, cell.Width)
				for end < columns {
					next := cellAt(y, end)
					if next.Foreground != cell.Foreground || next.Background != cell.Background || next.Bold != cell.Bold || next.Italic != cell.Italic || next.Underline != cell.Underline || next.Inverse != cell.Inverse {
						break
					}
					end++
				}
				run := ui.Rect{X: r.X + float64(x)*advance, Y: r.Y + float64(y)*height, W: float64(end-x) * advance, H: height}
				p.Fill(run, bg, 0)
				p.WithMonospaceFont(o.FontFamily, cell.Bold, cell.Italic, o.FontSize, func(q *ui.Painter) {
					for col := x; col < end; col++ {
						glyph := cellAt(y, col)
						if glyph.Continuation {
							continue
						}
						box := ui.Rect{X: r.X + float64(col)*advance, Y: run.Y, W: float64(max(1, glyph.Width)) * advance, H: height}
						clipped := q.Clipped(box)
						if !paintTerminalSymbol(clipped, box, glyph.Rune, fg) {
							clipped.Text(box.X, box.Y+baseline, glyph.Text(), fg)
						}
						if glyph.Underline {
							clipped.Fill(ui.Rect{X: box.X, Y: box.Y + min(height-1, baseline+1), W: box.W, H: 1}, fg, 0)
						}
					}
				})
				x = end
			}
		}

		if o.Selection != nil && o.Selection.active {
			start, end := o.Selection.rangeOffsets(columns)
			for y := first; y < last; y++ {
				lo, hi := max(0, start-y*columns), min(columns, end-y*columns)
				if hi <= lo {
					continue
				}
				box := ui.Rect{X: r.X + float64(lo)*advance, Y: r.Y + float64(y)*height, W: float64(hi-lo) * advance, H: height}
				selection := p.Theme().Focus
				selection.A = 70
				p.Fill(box, selection, 0)
			}
		}
		if o.InputBuffer != nil && o.InputBuffer.Composition() != "" {
			text := o.InputBuffer.Composition()
			width := 0
			for _, r := range text {
				width += runeColumns(r)
			}
			box := ui.Rect{X: r.X + float64(cx)*advance, Y: r.Y + float64(cy)*height, W: float64(max(1, width)) * advance, H: height}
			p.Fill(box, background, 0)
			p.MonospaceText(box.X, box.Y+baseline, text, o.FontFamily, false, o.FontSize, foreground)
			p.Fill(ui.Rect{X: box.X, Y: box.Y + box.H - 1, W: box.W, H: 1}, foreground, 0)
		}
		if cursor && cy >= first && cy < last && !(o.InputBuffer != nil && o.InputBuffer.Composition() != "") {
			glyph := cellAt(cy, cx)
			box := ui.Rect{X: r.X + float64(cx)*advance, Y: r.Y + float64(cy)*height, W: float64(max(1, glyph.Width)) * advance, H: height}
			cursorColor := foreground
			if !p.Focused() {
				p.Stroke(box, cursorColor, 0, 1)
			} else if !cursorBlink || p.Now()/blinkInterval%2 == 0 {
				switch cursorShape {
				case CursorUnderline:
					p.Fill(ui.Rect{X: box.X, Y: box.Y + box.H - 2, W: box.W, H: 2}, cursorColor, 0)
				case CursorBar:
					p.Fill(ui.Rect{X: box.X, Y: box.Y, W: 2, H: box.H}, cursorColor, 0)
				default:
					fg, bg := terminalColors(glyph, foreground, background)
					p.Fill(box, fg, 0)
					p.WithMonospaceFont(o.FontFamily, glyph.Bold, glyph.Italic, o.FontSize, func(q *ui.Painter) {
						q = q.Clipped(box)
						if !paintTerminalSymbol(q, box, glyph.Rune, bg) {
							q.Text(box.X, box.Y+baseline, glyph.Text(), bg)
						}
					})
				}
			}
		}
	}).Width(float64(columns) * advance).Height(float64(rows) * height).Role("terminal").Description(screen.Text()).CornerRadius(0).FocusRing(false)
	if cursor && cursorBlink && (o.InputBuffer == nil || o.InputBuffer.Composition() == "") {
		e.FocusInterval(blinkInterval)
	}
	if o.Selection != nil {
		e.OnPointer(func(ev ui.PointerEvent, r ui.Rect) {
			o.Selection.pointer(ev, r, advance, height, selectionRows(), columns)
		}).OnCopySelection(o.Selection.Text)
	}
	if o.OnInput != nil {
		e.OnTextInput(func(value string) {
			if o.ScrollState != nil {
				_, maximum := o.ScrollState.Limits()
				o.ScrollState.Y = maximum
			}
			o.OnInput([]byte(value))
		})
		e.OnPaste(func(value string) {
			if bracketedPaste {
				value = "\x1b[200~" + value + "\x1b[201~"
			}
			if o.ScrollState != nil {
				_, maximum := o.ScrollState.Limits()
				o.ScrollState.Y = maximum
			}
			o.OnInput([]byte(value))
		})
		e.OnKey(func(ev ui.KeyEvent) bool {
			value, ok := encodeKey(ev, applicationCursor)
			if !ok {
				return false
			}
			if o.ScrollState != nil {
				_, maximum := o.ScrollState.Limits()
				o.ScrollState.Y = maximum
			}
			o.OnInput([]byte(value))
			return true
		})
	}
	if o.InputBuffer != nil {
		e.InputMethod(o.InputBuffer, ui.Rect{X: float64(cx) * advance, Y: float64(cy) * height, W: advance, H: height}).FontFamily(o.FontFamily).FontSize(o.FontSize)
	}
	e.CaptureTab(true)
	if o.ScrollState != nil {
		return ui.ScrollArea(id+"/scroll", o.ScrollState, e).FocusTarget(id).FollowTail(true).Width(float64(columns)*advance+viewportScrollbarWidth).Height(float64(viewportRows)*height).Role("terminal").Padding(0).CornerRadius(0).FocusRing(false).WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
			bg := p.Theme().Surface
			if o.Background != nil {
				bg = *o.Background
			}
			p.Fill(a.Bounds, bg, 0)
			return true
		}, false)
	}
	return e
}

const viewportScrollbarWidth = 10

// ViewportCells measures the fixed terminal grid within the outer /scroll
// viewport, including the component's own scrollbar allocation.
func ViewportCells(family string, size, width, height float64) (columns, rows int) {
	if size == 0 {
		size = 13
	}
	advance, line, _ := ui.MonospaceFamilyMetrics(family, size)
	if advance <= 0 || line <= 0 {
		return 1, 1
	}
	columns = max(1, min(1000, int(max(0, width-viewportScrollbarWidth)/advance)))
	rows = max(1, min(1000, 262144/columns, int(max(0, height)/line)))
	return columns, rows
}
func terminalColors(cell Cell, foreground, background color.NRGBA) (fg, bg color.NRGBA) {
	fg, bg = cell.Foreground, cell.Background
	if fg.A == 0 {
		fg = foreground
	}
	if bg.A == 0 {
		bg = background
	}
	if cell.Inverse {
		fg, bg = bg, fg
	}
	return
}
