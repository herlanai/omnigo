package baseui

import (
	"math"
	"unicode/utf8"
)

// SelectableText displays document text without input chrome. The caller owns
// the buffer so selection survives remounts. It is read-only, wraps by default,
// and sizes itself to the rendered lines rather than an input field height.
func SelectableText(id, label string, buffer *TextBuffer) *Element {
	e := Textarea(id, label, buffer).ReadOnly(true).Height(0).InputTextInset(0)
	e.selectableText = true
	e.wrap = true
	return e
}
func (s *Surface) selectableRows(e *Element, width float64) []codeVisualLine {
	if !e.wrap {
		width = math.MaxFloat64
	}
	return codeVisualLines(e.buffer.String(), max(1, width), s.face)
}
func (s *Surface) measureSelectableText(e *Element, width float64) (float64, float64) {
	if e.width > 0 {
		width = e.width
	}
	rows := s.selectableRows(e, width)
	w := 0.0
	for _, row := range rows {
		w = max(w, codeTextWidth(s, e.buffer.String()[row.Start:row.End]))
	}
	if e.width > 0 {
		w = e.width
	}
	h := float64(len(rows)) * s.lineHeight()
	if e.height > 0 {
		h = e.height
	}
	return w, h
}
func (s *Surface) drawSelectableText(p *Painter, item entry) {
	e := item.element
	metrics := s.textSurface(e)
	rows := metrics.selectableRows(e, item.bounds.W)
	source := e.buffer.String()
	anchor, caret := e.buffer.Selection()
	start, end := min(anchor, caret), max(anchor, caret)
	fg := s.theme.Text
	if e.textColor != nil {
		fg = *e.textColor
	}
	if item.disabled {
		fg = blend(fg, s.theme.Background, .5)
	}
	height := metrics.lineHeight()
	for i, row := range rows {
		y := item.bounds.Y + float64(i)*height
		if y+height < p.clip.Y || y > p.clip.Y+p.clip.H {
			continue
		}
		line := source[row.Start:row.End]
		offset := utf8.RuneCountInString(source[:row.Start])
		runes := []rune(line)
		lo, hi := max(0, start-offset), min(len(runes), end-offset)
		if hi > lo {
			left := codeTextWidth(metrics, string(runes[:lo]))
			right := codeTextWidth(metrics, string(runes[:hi]))
			p.Fill(Rect{item.bounds.X + left, y, right - left, height}, s.theme.Selection, 0)
		}
		p.Text(item.bounds.X, y+float64(metrics.face.Metrics().Ascent.Ceil()), codeExpanded(line, 0), fg)
	}
}
func (s *Surface) selectPlainText(item entry, x, y float64, extend bool) {
	e := item.element
	metrics := s.textSurface(e)
	rows := metrics.selectableRows(e, item.bounds.W)
	row := rows[max(0, min(len(rows)-1, int((y-item.bounds.Y)/metrics.lineHeight())))]
	source := e.buffer.String()
	text := []rune(source[row.Start:row.End])
	column := len(text)
	left := 0.0
	for i := range text {
		right := codeTextWidth(metrics, string(text[:i+1]))
		if x-item.bounds.X < (left+right)/2 {
			column = i
			break
		}
		left = right
	}
	caret := e.buffer.snapGrapheme(utf8.RuneCountInString(source[:row.Start]) + column)
	anchor := caret
	if extend {
		anchor, _ = e.buffer.Selection()
	}
	e.buffer.Select(anchor, caret)
}
