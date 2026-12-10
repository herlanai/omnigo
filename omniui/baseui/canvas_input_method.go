package baseui

// InputMethod enables native marked-text composition for a Canvas whose
// committed input belongs to an external model (for example a terminal PTY).
// Keep buffer across remounts; it holds only preedit text. Committed input is
// delivered exactly once through OnTextInput, then the buffer is cleared.
// caret is relative to the canvas and anchors the native candidate window.
// The canvas painter owns rendering buffer.Composition().
func (e *Element) InputMethod(buffer *TextBuffer, caret Rect) *Element {
	if e.kind != CustomKind || buffer == nil || !finite(caret.X) || !finite(caret.Y) || !finite(caret.W) || !finite(caret.H) || caret.W < 0 || caret.H <= 0 {
		panic("baseui: InputMethod requires a canvas, buffer and valid caret rectangle")
	}
	e.buffer = buffer
	e.inputMethod = true
	e.inputMethodCaret = caret
	return e
}

// OnPointer handles primary pointer events in a custom control. Bounds are in
// surface coordinates, matching event coordinates. Capture continues through
// move/up outside the control, and cancel is delivered if capture is lost.
func (e *Element) OnPointer(fn func(PointerEvent, Rect)) *Element {
	if fn == nil {
		e.onPointer = nil
	} else {
		e.onPointer = func(ev PointerEvent, r, viewport Rect) { fn(ev, r) }
	}
	return e
}
