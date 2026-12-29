package baseui

import (
	"image/color"
	"math"
	"slices"
)

// ScrollMark identifies a position or span on the vertical scrollbar.
// Start and End are fractions of the full content height, in [0,1].
// Omit End for a point. A zero Color uses the theme's focus color.
type ScrollMark struct {
	Start, End float64
	Color      color.NRGBA
}

type scrollDecorations struct {
	marks  []ScrollMark
	gutter func(gutterLayout)
}

// ScrollMarks paints an overview on a ScrollArea's existing track. Marks
// don't intercept clicks or drags. Later marks take precedence on overlap.
func (e *Element) ScrollMarks(marks []ScrollMark) *Element {
	if e.kind != ScrollKind {
		panic("baseui: ScrollMarks requires a scroll area")
	}
	if len(marks) == 0 && e.scrollDecor == nil {
		return e
	}
	for _, m := range marks {
		if !finite(m.Start) || m.Start < 0 || m.Start > 1 || !finite(m.End) || m.End > 1 || m.End != 0 && m.End < m.Start {
			panic("baseui: invalid scroll mark")
		}
	}
	var d scrollDecorations
	if e.scrollDecor != nil {
		d = *e.scrollDecor
	}
	d.marks = slices.Clone(marks)
	e.scrollDecor = &d
	return e
}

func paintScrollMarks(p *Painter, track Rect, marks []ScrollMark, disabled bool) {
	if len(marks) == 0 || track.H <= 0 || track.W <= 0 {
		return
	}
	// Leave the right edge of the thumb visible even inside a long span.
	track.W = max(1, track.W-2)
	var previous Rect
	var ink color.NRGBA
	for _, m := range marks {
		c := m.Color
		if c.A == 0 {
			c = p.theme.Focus
		}
		if disabled {
			c = blend(c, p.theme.Background, .5)
		}
		y := min(math.Floor(track.H*m.Start), max(0, track.H-2))
		end := min(track.H, max(y+2, math.Ceil(track.H*m.End)))
		r := Rect{X: track.X, Y: track.Y + y, W: track.W, H: end - y}
		if c.A == 255 && previous == r && ink == c {
			continue
		}
		p.Fill(r, c, 0)
		previous, ink = r, c
	}
}
