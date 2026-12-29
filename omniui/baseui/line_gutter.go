package baseui

import (
	"image/color"
	"maps"
	"strconv"
)

// GutterMark describes one source line. Label is both the accessible hint
// and the tooltip. With no Icon a dot is drawn using Color or theme.Focus.
type GutterMark struct {
	Icon  IconSource
	Color color.NRGBA
	Label string
}

// LineGutter reserves a fixed column beside the line numbers. Keys and
// OnClick arguments are zero-based source lines, independent of scrolling,
// wrapping and folding. The application owns the marks and updates them
// when the source changes. OnClick also enables actions on unmarked lines.
type LineGutter struct {
	Marks   map[int]GutterMark
	OnClick func(line int)
}

func (g *LineGutter) snapshot() *LineGutter {
	if g == nil {
		return nil
	}
	return &LineGutter{Marks: maps.Clone(g.Marks), OnClick: g.OnClick}
}

const lineGutterWidth = 20

// Materialize only visible lines. Use ordinary buttons, tooltips and image
// roles so the native accessibility tree and keyboard see the same marks.
type gutterLayout struct {
	s              *Surface
	scroll         *Element
	viewport, clip Rect
	disabled       bool
	modal          string
}

func (e *Element) lineGutter(layout func(gutterLayout)) {
	if e.scrollDecor == nil {
		e.scrollDecor = &scrollDecorations{}
	}
	e.scrollDecor.gutter = layout
}

func (g gutterLayout) rows(top, h float64, count int, draw func(int, float64)) {
	if g.clip.W <= 0 || g.clip.H <= 0 || !finite(h) || h <= 0 {
		return
	}
	y := g.viewport.Y + top - g.scroll.scroll.Y
	first := max(0, int((g.clip.Y-y)/h))
	for row := first; row < count; row++ {
		pos := y + float64(row)*h
		if pos >= g.clip.Y+g.clip.H {
			break
		}
		draw(row, pos)
	}
}

func (g gutterLayout) cell(column *LineGutter, side string, line int, box Rect) {
	if column == nil || line < 0 || box.W <= 0 {
		return
	}
	mark, found := column.Marks[line]
	if !found && column.OnClick == nil {
		return
	}
	group := g.scroll.id + "/gutter/" + side
	id := group + "/" + strconv.Itoa(line)
	label := "Line " + strconv.Itoa(line+1)
	if side != "source" {
		label += " (" + side + ")"
	}
	if mark.Label != "" {
		label += " · " + mark.Label
	}
	paint := func(p *Painter, r Rect, disabled bool) {
		if !found {
			return
		}
		c := mark.Color
		if c.A == 0 {
			c = p.theme.Focus
		}
		if disabled {
			c = blend(c, p.theme.Background, .5)
		}
		size := min(14, r.H, r.W)
		if mark.Icon == nil {
			size = min(size, 8)
		}
		ink := Rect{r.X + (r.W-size)/2, r.Y + (r.H-size)/2, size, size}
		if mark.Icon == nil || p.Icon(mark.Icon, ink, c, 0) != nil {
			p.Fill(ink, c, size/2)
		}
	}
	var cell *Element
	if click := column.OnClick; click != nil {
		cell = Button(id, "", func() { click(line) }).Label(label).Variant(Ghost).CornerRadius(4)
		cell.readOnly = g.scroll.readOnly
		cell.focusGroup = group
		cell.onKey = func(ev KeyEvent) bool {
			switch ev.Key {
			case "Up", "Down":
				step := 1
				if ev.Key == "Up" {
					step = -1
				}
				for j := g.s.index[id] + step; j >= 0 && j < len(g.s.entries); j += step {
					item := g.s.entries[j]
					if item.element.focusGroup == group && g.s.Focus(item.element.id) {
						return true
					}
				}
			}
			return false
		}
		cell.WithSurfacePainter(func(p *Painter, a SurfaceAppearance) bool {
			if !a.ReadOnly && (a.Hovered || a.Pressed) {
				p.Fill(a.Bounds.inset(1), p.theme.Hover, 4)
			}
			paint(p, a.Bounds, a.Disabled)
			return true
		}, false)
	} else {
		cell = Canvas(id, label, func(p *Painter, r Rect) { paint(p, r, g.disabled) }).Role("img")
	}
	g.s.layout(cell, box, g.clip, g.disabled, g.modal, g.scroll.id)
	if mark.Label != "" {
		g.s.deferOverlay(Tooltip(id+"/tip", id, mark.Label).Placement(Beside), g.disabled, g.modal, g.scroll.id)
	}
}

func layoutCodeGutter(g gutterLayout) {
	e := g.scroll.children[0]
	if e.buffer.Composition() != "" {
		return
	}
	config := e.codeConfig
	metrics := g.s.textSurface(e)
	height := codeLineHeight(e, metrics)
	var rows []codeVisualLine
	count := e.buffer.document.LineCount()
	if config.SoftWrap || len(config.foldState.Folded) != 0 {
		rows = codeRowsAt(e, e.buffer.String(), g.viewport.W, metrics)
		count = len(rows)
	}
	g.rows(codeTextTop(e), height, count, func(row int, y float64) {
		line := row
		if rows != nil {
			if rows[row].Continued {
				return
			}
			line = rows[row].Line
		}
		g.cell(config.Gutter, "source", line, Rect{g.viewport.X, y, lineGutterWidth, height})
	})
}
