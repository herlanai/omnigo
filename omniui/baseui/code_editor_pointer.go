package baseui

import "unicode/utf8"

func (s *Surface) codePoint(item entry, x, y float64) int {
	e := item.element
	metrics := s.textSurface(e)
	view := metrics.editorView(e, e.buffer.document, item.bounds.W)
	if stop, ok := view.hit(item.bounds, x, y, e.buffer.caret); ok {
		return stop.at
	}
	source := e.buffer.String()
	rows := codeRowsAt(e, source, item.bounds.W, metrics)
	row := max(0, min(len(rows)-1, int((y-item.bounds.Y-codeTextTop(e))/codeLineHeight(e, metrics))))
	start, end := rows[row].Start, rows[row].End
	local := x - item.bounds.X - inputTextInset(e)
	advance := codeAdvance{face: metrics.face}
	left := 0.0
	for at := start; at < end; {
		r, n := utf8.DecodeRuneInString(source[at:])
		advance.add(r)
		right := float64(advance.width.Ceil())
		if local < (left+right)/2 {
			return e.buffer.snapGrapheme(e.buffer.Snapshot().RuneOffset(at))
		}
		left = right
		at += n
	}
	return e.buffer.snapGrapheme(e.buffer.Snapshot().RuneOffset(end))
}
func codeSelectionUnit(b *TextBuffer, at, unit int) (int, int) {
	source := []rune(b.String())
	if unit >= 3 {
		start, end := codeLineRange(source, at)
		if end < len(source) {
			end++
		}
		return start, end
	}
	if at == len(source) && at > 0 {
		at--
	}
	if len(source) == 0 {
		return 0, 0
	}
	class := codeWord(source[at])
	a, z := at, at+1
	for a > 0 && codeWord(source[a-1]) == class {
		a--
	}
	for z < len(source) && codeWord(source[z]) == class {
		z++
	}
	if b.snapGrapheme(a) != a {
		a = b.prevGrapheme(a)
	}
	if b.snapGrapheme(z) != z {
		z = b.nextGrapheme(z)
	}
	return a, z
}
func (s *Surface) codePointerDown(item entry, ev PointerEvent) bool {
	if item.element.codeConfig == nil {
		return false
	}
	state := item.element.codeConfig.foldState
	if state == nil {
		return false
	}
	state.pointerUnit = 0
	if ev.Alt && item.element.buffer.Composition() == "" {
		at := s.codePoint(item, ev.X, ev.Y)
		if state.AddCursor(at) {
			state.pointerUnit = 1
			s.touch()
			return true
		}
	}
	if ev.Clicks < 2 {
		return false
	}
	state.pointerUnit = min(3, ev.Clicks)
	at := s.codePoint(item, ev.X, ev.Y)
	a, z := codeSelectionUnit(state.Text, at, state.pointerUnit)
	state.pointerStart, state.pointerEnd = a, z
	state.Text.Select(a, z)
	state.goalValid = false
	s.touch()
	return true
}
func (s *Surface) codePointerDrag(item entry, x, y float64) bool {
	if item.element.codeConfig == nil {
		return false
	}
	state := item.element.codeConfig.foldState
	if state == nil || state.pointerUnit == 0 {
		return false
	}
	at := s.codePoint(item, x, y)
	if state.pointerUnit == 1 {
		state.SetSelections(append([]CodeSelection{{state.Text.anchor, at}}, state.Text.extra...)...)
		s.touch()
		return true
	}
	a, z := codeSelectionUnit(state.Text, at, state.pointerUnit)
	if at < state.pointerStart {
		state.Text.Select(state.pointerEnd, a)
	} else {
		state.Text.Select(state.pointerStart, z)
	}
	s.touch()
	return true
}
func (s *Surface) codeContextSelection(item entry, x, y float64) bool {
	if item.element.codeConfig == nil || item.element.buffer == nil {
		return false
	}
	at := s.codePoint(item, x, y)
	b := item.element.buffer
	a, z := b.Selection()
	if at < min(a, z) || at > max(a, z) || a == z {
		b.Select(at, at)
	}
	s.changeFocus(item.element.id)
	s.touch()
	return true
}
