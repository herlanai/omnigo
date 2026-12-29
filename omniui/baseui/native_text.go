package baseui

import (
	"errors"
	"sort"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/herlanai/omnigo/internal/text/rope"
)

// TextRange uses UTF-16 code units, as required by native text services. Location
// -1 means the current selection for edits and no marked range in snapshots.
type TextRange struct{ Location, Length int }
type NativeTextState struct {
	Text             string
	Selected, Marked TextRange
	Editable         bool
}

func utf16Length(text string) int {
	n := 0
	for _, r := range text {
		n += utf16.RuneLen(r)
	}
	return n
}
func rangeBytes(text string, r TextRange) (int, int, bool) {
	if r.Location < 0 || r.Length < 0 {
		return 0, 0, false
	}
	doc := rope.New(text)
	total := doc.Summary().UTF16
	if r.Location > total || r.Length > total-r.Location {
		return 0, 0, false
	}
	a, b := doc.FromUTF16(r.Location), doc.FromUTF16(r.Location+r.Length)
	return a, b, doc.UTF16(a) == r.Location && doc.UTF16(b) == r.Location+r.Length
}

// NativeText returns the focused input's virtual document, including uncommitted
// marked text. Call only on the UI goroutine. Read-only text remains queryable.
func (s *Surface) NativeText() (NativeTextState, bool) { return s.nativeText(s.focus) }

// AccessibleText exposes an input's text state to native assistive technology.
// It does not move focus or permit mutation of disabled controls.
func (s *Surface) AccessibleText(id string) (NativeTextState, bool) {
	state, ok := s.nativeText(id)
	e, found := s.enabled(id)
	if ok && found {
		state.Editable = !e.element.readOnly
	}
	if ok && found && e.element.password {
		at, end, valid := rangeBytes(state.Text, state.Selected)
		if valid {
			state.Selected.Location = utf8.RuneCountInString(state.Text[:at])
			state.Selected.Length = utf8.RuneCountInString(state.Text[at:end])
		}
		state.Text = maskPassword(state.Text)
		state.Marked = TextRange{-1, 0}
	}
	return state, ok
}
func (s *Surface) nativeText(id string) (NativeTextState, bool) {
	e, ok := s.enabled(id)
	if !ok || e.element.buffer == nil {
		return NativeTextState{}, false
	}
	b := e.element.buffer
	a, c := b.Selection()
	lo, hi := min(a, c), max(a, c)
	start, end := b.document.FromRune(lo), b.document.FromRune(hi)
	state := NativeTextState{Text: b.String(), Selected: TextRange{b.document.UTF16(start), b.document.UTF16(end) - b.document.UTF16(start)}, Marked: TextRange{-1, 0}, Editable: e.element.acceptsComposition()}
	if b.composition != "" {
		state.Text = b.String()[:start] + b.composition + b.String()[end:]
		state.Marked = TextRange{b.document.UTF16(start), utf16Length(b.composition)}
		selected := b.markedSelection
		if _, _, ok := rangeBytes(b.composition, selected); !ok {
			selected = TextRange{state.Marked.Length, 0}
		}
		state.Selected = TextRange{state.Marked.Location + selected.Location, selected.Length}
	}
	return state, true
}

// EditNativeText replaces a native UTF-16 range. selected is relative to inserted
// text and marks the result; nil commits one undoable edit. Invalid/split-surrogate
// ranges are rejected without changing text, selection or undo history.
func (s *Surface) EditNativeText(text string, replacement TextRange, selected *TextRange) error {
	state, ok := s.NativeText()
	if !ok || !state.Editable {
		return errors.New("baseui: no editable native input")
	}
	text = strings.ToValidUTF8(text, "�")
	if selected != nil {
		if _, _, valid := rangeBytes(text, *selected); !valid {
			return errors.New("baseui: invalid marked selection")
		}
	}
	if replacement.Location == -1 {
		replacement = state.Selected
		if state.Marked.Location >= 0 {
			replacement = state.Marked
		}
	}
	a, z, valid := rangeBytes(state.Text, replacement)
	if !valid {
		return errors.New("baseui: invalid native replacement range")
	}
	item, _ := s.enabled(s.focus)
	b := item.element.buffer
	unionA, unionZ := a, z
	markA, markZ := 0, 0
	originalA, originalZ := b.document.FromRune(min(b.anchor, b.caret)), b.document.FromRune(max(b.anchor, b.caret))
	if state.Marked.Location >= 0 {
		markA, markZ, _ = rangeBytes(state.Text, state.Marked)
		unionA = min(a, markA)
		unionZ = max(z, markZ)
	}
	value := state.Text[unionA:a] + text + state.Text[z:unionZ]
	nativeToOriginal := func(offset int) int {
		if state.Marked.Location < 0 {
			return offset
		}
		if offset <= markA {
			return offset
		}
		if offset >= markZ {
			return originalZ + offset - markZ
		}
		return originalA
	}
	begin, end := nativeToOriginal(unionA), nativeToOriginal(unionZ)
	s.touch()
	return guarded(func() {
		// The native input service sees only the primary selection. Keep
		// parallel carets while it composes over that exact selection.
		if begin != originalA || end != originalZ {
			b.Select(b.document.RuneOffset(begin), b.document.RuneOffset(end))
		}
		if selected != nil {
			b.SetComposition(value)
			b.markedSelection = TextRange{utf16Length(state.Text[unionA:a]) + selected.Location, selected.Length}
		} else {
			b.CancelComposition()
			s.replaceInput(item.element, value)
		}
	})
}
func (s *Surface) CancelComposition() {
	if item, ok := s.enabled(s.focus); ok && item.element.buffer != nil {
		item.element.buffer.CancelComposition()
		s.touch()
	}
}

// NativeTextRect returns an insertion rectangle in surface coordinates for an
// exact UTF-16 boundary. It uses the same font and scrolling rules as painting.
func (s *Surface) NativeTextRect(location int) (Rect, bool) {
	return s.TextInsertionRect(s.focus, location)
}

// TextInsertionRect returns UTF-16 insertion geometry without stealing focus.
func (s *Surface) TextInsertionRect(id string, location int) (Rect, bool) {
	state, ok := s.nativeText(id)
	if !ok {
		return Rect{}, false
	}
	at, _, valid := rangeBytes(state.Text, TextRange{location, 0})
	if !valid {
		return Rect{}, false
	}
	item, _ := s.enabled(id)
	e := item.element
	metrics := s.textSurface(e)
	if e.inputMethod {
		r := e.inputMethodCaret
		r.X += item.bounds.X + metrics.textWidth(state.Text[:at])
		r.Y += item.bounds.Y
		return r, true
	}
	if !e.password && !e.selectableText && e.otpLength == 0 {
		doc := e.buffer.document
		caret := e.buffer.caret
		if state.Marked.Location >= 0 {
			doc = rope.New(state.Text)
			caret = doc.RuneOffset(doc.FromUTF16(state.Selected.Location + state.Selected.Length))
		}
		view := metrics.editorView(e, doc, item.bounds.W)
		if rect, ok := view.caretRect(item.bounds, doc.RuneOffset(at), caret); ok {
			return rect, true
		}
	}
	if e.codeConfig != nil || e.selectableText {
		rows := codeRowsAt(e, state.Text, item.bounds.W, metrics)
		if e.selectableText {
			rows = metrics.selectableRows(e, item.bounds.W)
		}
		row := codeRowForOffset(rows, at)
		height := codeLineHeight(e, metrics)
		x := item.bounds.X + inputTextInset(e) + codeTextWidth(metrics, state.Text[rows[row].Start:max(rows[row].Start, min(at, rows[row].End))])
		return Rect{X: x, Y: item.bounds.Y + codeTextTop(e) + float64(row)*height, W: 1, H: height}, true
	}
	prefix := state.Text[:at]
	line := strings.Count(prefix, "\n")
	start := strings.LastIndex(prefix, "\n") + 1
	height := metrics.lineHeight()
	top := item.bounds.Y + codeTextTop(e)
	if e.kind == InputKind {
		top = item.bounds.Y + (item.bounds.H-height)/2
		line = 0
	}
	inset := inputTextInset(e)
	x := item.bounds.X + inset + metrics.textWidth(inputDisplay(e, prefix[start:]))
	if e.kind == InputKind {
		caret, _, _ := rangeBytes(state.Text, TextRange{state.Selected.Location + state.Selected.Length, 0})
		x -= max(0, metrics.textWidth(inputDisplay(e, state.Text[:caret]))-(item.bounds.W-2*inset))
	}
	if e.otpLength > 0 {
		pitch, _ := otpGeometry(item.bounds, e.otpLength)
		x = item.bounds.X + min(item.bounds.W, float64(utf8.RuneCountInString(prefix))*pitch)
		top = item.bounds.Y + (item.bounds.H-height)/2
	}
	return Rect{X: x, Y: top + float64(line)*height, W: 1, H: height}, true
}

// nearestCluster compares the hit point to the midpoint of successive
// graphemes. Both location arguments and the result are UTF-8 byte offsets.
func nearestCluster(text string, x float64, width func(string) float64) int {
	l := clusterLine{text, clusterEnds(text)}
	i := sort.Search(l.count(), func(i int) bool {
		return x < (width(text[:l.at(i)])+width(text[:l.at(i+1)]))/2
	})
	return l.at(i)
}

func (s *Surface) NativeTextIndex(x, y float64) (int, bool) {
	state, ok := s.NativeText()
	if !ok {
		return 0, false
	}
	item, _ := s.enabled(s.focus)
	doc := item.element.buffer.document
	if state.Marked.Location >= 0 {
		doc = rope.New(state.Text)
	}
	metrics := s.textSurface(item.element)
	if n := item.element.otpLength; n > 0 {
		index := otpIndex(item.bounds, n, x)
		for pos := range state.Text {
			if index == 0 {
				return doc.UTF16(pos), true
			}
			index--
		}
		return doc.Summary().UTF16, true
	}
	if item.element.inputMethod {
		left := item.bounds.X + item.element.inputMethodCaret.X
		return doc.UTF16(nearestCluster(state.Text, x-left, metrics.textWidth)), true
	}
	if !item.element.password && !item.element.selectableText {
		caret := item.element.buffer.caret
		if state.Marked.Location >= 0 {
			caret = doc.RuneOffset(doc.FromUTF16(state.Selected.Location + state.Selected.Length))
		}
		view := metrics.editorView(item.element, doc, item.bounds.W)
		if stop, ok := view.hit(item.bounds, x, y, caret); ok {
			return doc.UTF16(doc.FromRune(stop.at)), true
		}
	}
	row := 0
	if item.element.kind == TextareaKind {
		row = max(0, min(doc.LineCount()-1, int((y-item.bounds.Y-8)/metrics.lineHeight())))
	}
	start, end := doc.LineStart(row), doc.LineEnd(row)
	if item.element.codeConfig != nil || item.element.selectableText {
		rows := codeRowsAt(item.element, state.Text, item.bounds.W, metrics)
		if item.element.selectableText {
			rows = metrics.selectableRows(item.element, item.bounds.W)
		}
		row = max(0, min(len(rows)-1, int((y-item.bounds.Y-codeTextTop(item.element))/codeLineHeight(item.element, metrics))))
		start, end = rows[row].Start, rows[row].End
		left := item.bounds.X + inputTextInset(item.element)
		at := nearestCluster(state.Text[start:end], x-left, func(v string) float64 { return codeTextWidth(metrics, v) })
		return doc.UTF16(start + at), true
	}
	inset := inputTextInset(item.element)
	left := item.bounds.X + inset
	width := func(v string) float64 { return metrics.textWidth(inputDisplay(item.element, v)) }
	if item.element.kind == InputKind {
		caret := doc.FromUTF16(state.Selected.Location + state.Selected.Length)
		left -= max(0, width(state.Text[:caret])-(item.bounds.W-2*inset))
	}
	return doc.UTF16(start + nearestCluster(state.Text[start:end], x-left, width)), true
}

// AccessibilityAction invokes an existing control operation on the UI goroutine.
// Removed, disabled and read-only targets reject mutations; values use normal
// input validation and callbacks rather than directly assigning the buffer.
func (s *Surface) AccessibilityAction(id, action, value string) error {
	item, ok := s.enabled(id)
	if !ok {
		return errors.New("baseui: inaccessible target")
	}
	if action == "focus" {
		if !s.Focus(id) {
			return errors.New("baseui: target cannot receive focus")
		}
		return nil
	}
	if item.element.readOnly {
		return errors.New("baseui: read-only target")
	}
	switch action {
	case "press":
		if item.element.activate == nil {
			return errors.New("baseui: target has no press action")
		}
		if item.element.shortcut != nil && !s.Focus(id) {
			return errors.New("baseui: shortcut recorder cannot receive focus")
		}
		return guarded(item.element.activate)
	case "value":
		if item.element.buffer == nil {
			return errors.New("baseui: target has no text value")
		}
		return guarded(func() {
			item.element.buffer.CancelComposition()
			item.element.buffer.Select(0, item.element.buffer.document.Summary().Runes)
			s.replaceInput(item.element, value)
		})
	case "increment", "decrement":
		if !item.element.adjustable() {
			return errors.New("baseui: target has no adjustment action")
		}
		if !s.Focus(id) {
			return errors.New("baseui: target cannot receive focus")
		}
		if item.element.kind == CustomKind {
			if action == "increment" {
				return s.Key(KeyEvent{Key: "Up"})
			}
			return s.Key(KeyEvent{Key: "Down"})
		}
		key := "Right"
		if action == "decrement" {
			key = "Left"
		}
		return s.Key(KeyEvent{Key: key})
	}
	return errors.New("baseui: unknown accessibility action")
}

// SelectAccessibleText changes selection without editing content. Read-only
// inputs allow selection. Active composition must be finished or canceled first.
func (s *Surface) SelectAccessibleText(id string, selection TextRange) error {
	item, ok := s.enabled(id)
	if !ok || item.element.buffer == nil {
		return errors.New("baseui: inaccessible text")
	}
	b := item.element.buffer
	if b.composition != "" {
		return errors.New("baseui: selection during composition")
	}
	a, z, valid := rangeBytes(b.String(), selection)
	if !valid {
		return errors.New("baseui: invalid accessible selection")
	}
	b.Select(b.document.RuneOffset(a), b.document.RuneOffset(z))
	return nil
}
