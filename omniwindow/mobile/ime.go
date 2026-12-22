package mobile

import (
	"errors"
	"unicode/utf16"
	"unicode/utf8"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

// The native keyboard owns the preedit while the surface owns committed text.
// All native callbacks enter the app event queue as immutable snapshots.
type imeEvent struct {
	generation uint64
	state      ui.NativeTextState
	err        error
}
type imeSession struct {
	generation        uint64
	field             string
	last              ui.NativeTextState
	beforeMark        string
	multiline, secure bool
	dismiss           func()
}
type openKeyboard func(ui.NativeTextState, bool, bool, func(ui.NativeTextState, error)) (func(), error)

func (s *imeSession) close() {
	if s.field == "" {
		return
	}
	s.generation++
	if s.dismiss != nil {
		s.dismiss()
	}
	s.field, s.last, s.dismiss, s.beforeMark = "", ui.NativeTextState{}, nil, ""
}

// Recreate the session only on focus, trait or external document changes.
// In particular do not echo each keystroke back into the native input service.
func (s *imeSession) sync(c *canvas, open openKeyboard, send func(any)) error {
	if !c.active || c.surface == nil || c.closed {
		s.close()
		return nil
	}
	field := c.surface.Focused()
	next, ok := c.surface.NativeText()
	if !ok || !next.Editable {
		s.close()
		return nil
	}
	multi, secure := c.surface.NativeTextTraits()
	if field == s.field && s.last == next && multi == s.multiline && secure == s.secure {
		return nil
	}
	s.close()
	// A hardware input method already owns the composition.
	if next.Marked.Location >= 0 {
		return nil
	}
	s.generation++
	current := s.generation
	s.field, s.last, s.multiline, s.secure = field, next, multi, secure
	var err error
	s.dismiss, err = open(next, multi, secure, func(text ui.NativeTextState, err error) {
		send(imeEvent{current, text, err})
	})
	return err
}

func (s *imeSession) apply(c *canvas, event imeEvent) error {
	if event.generation != s.generation || s.field == "" || c.closed || !c.active || c.surface == nil || c.surface.Focused() != s.field {
		return nil
	}
	if event.err != nil {
		return event.err
	}
	state, ok := c.surface.NativeText()
	if !ok || !state.Editable || state != s.last {
		return nil
	}
	next := event.state
	next.Editable = true
	if state == next {
		return nil
	}
	if state.Marked.Location < 0 && next.Marked.Location >= 0 {
		s.beforeMark = state.Text
	}
	if state.Marked.Location >= 0 && next.Marked.Location < 0 && next.Text == s.beforeMark &&
		validBoundary(next.Text, next.Selected.Location) && next.Selected.Length >= 0 &&
		validBoundary(next.Text, next.Selected.Location+next.Selected.Length) {
		// Reverting to the committed document cancels preedit. Replacing the
		// original selection with itself would create a spurious undo step.
		c.surface.CancelComposition()
		state, _ = c.surface.NativeText()
	}
	if err := s.applyInput(c.surface, state, next); err != nil {
		return err
	}
	if next.Marked.Location < 0 {
		s.beforeMark = ""
	}
	// If input filters, parallel carets or callbacks changed the result,
	// sync() will replace this native session on the next paint.
	s.last = next
	return c.mount()
}

func validBoundary(text string, offset int) bool {
	if offset < 0 {
		return false
	}
	for _, r := range text {
		if offset == 0 {
			return true
		}
		offset -= utf16.RuneLen(r)
		if offset < 0 {
			return false
		}
	}
	return offset == 0
}

func (s *imeSession) applyInput(surface *ui.Surface, old, next ui.NativeTextState) error {
	sel, mark := next.Selected, next.Marked
	end := sel.Location + sel.Length
	if !utf8.ValidString(next.Text) || sel.Length < 0 || !validBoundary(next.Text, sel.Location) || !validBoundary(next.Text, end) {
		return errors.New("mobile: invalid native selection")
	}
	if mark.Location >= 0 {
		stop := mark.Location + mark.Length
		if mark.Length <= 0 || sel.Location < mark.Location || end > stop || !validBoundary(next.Text, mark.Location) || !validBoundary(next.Text, stop) {
			return errors.New("mobile: invalid native composition")
		}
	}
	// Keep both the previous and next composing spans inside the change.
	// This also commits a composition whose final string did not change.
	if old.Text != next.Text || old.Marked.Location >= 0 || mark.Location >= 0 {
		value, replace := inputChange(old, next)
		var selected *ui.TextRange
		if mark.Location >= 0 {
			// A keyboard may commit one syllable and begin the next one in
			// the same native transaction. Only the active span is preedit.
			offset := mark.Location - replace.Location
			from, to := -1, len(value)
			units := 0
			for i, r := range value {
				if units == offset {
					from = i
				}
				if units == offset+mark.Length {
					to = i
					break
				}
				units += utf16.RuneLen(r)
			}
			if from < 0 || from >= to {
				return errors.New("mobile: composition outside replacement")
			}
			if from != 0 || to != len(value) {
				committed := value[:from] + value[to:]
				if err := surface.EditNativeText(committed, replace, nil); err != nil {
					return err
				}
				current, ok := surface.NativeText()
				if !ok || !current.Editable || surface.Focused() != s.field {
					return nil
				}
				s.beforeMark = current.Text
				value = value[from:to]
				replace = ui.TextRange{Location: mark.Location}
			}
			selected = &ui.TextRange{Location: sel.Location - replace.Location, Length: sel.Length}
		}
		if err := surface.EditNativeText(value, replace, selected); err != nil {
			return err
		}
	}
	current, ok := surface.NativeText()
	if ok && current.Text == next.Text && current.Selected != sel && current.Marked.Location < 0 {
		return surface.SelectAccessibleText(surface.Focused(), sel)
	}
	return nil
}

// inputChange finds one contiguous UTF-16 replacement without allocating
// UTF-16 copies or splitting surrogate pairs, even for repeated characters.
func inputChange(old, next ui.NativeTextState) (string, ui.TextRange) {
	a, b := old.Text, next.Text
	left := next.Selected.Location
	if old.Marked.Location >= 0 {
		left = min(left, old.Marked.Location)
	}
	if next.Marked.Location >= 0 {
		left = min(left, next.Marked.Location)
	}
	start, units := 0, 0
	for units < left && start < len(a) && start < len(b) {
		r, n := utf8.DecodeRuneInString(a[start:])
		q, _ := utf8.DecodeRuneInString(b[start:])
		if r != q {
			break
		}
		units += utf16.RuneLen(r)
		start += n
	}
	count := func(text string) int {
		v := 0
		for _, r := range text {
			v += utf16.RuneLen(r)
		}
		return v
	}
	i, j := len(a), len(b)
	aEnd, bEnd := units+count(a[start:]), units+count(b[start:])
	aMin, bMin := units, units
	if old.Marked.Location >= 0 {
		aMin = old.Marked.Location + old.Marked.Length
	}
	if next.Marked.Location >= 0 {
		bMin = next.Marked.Location + next.Marked.Length
	}
	for i > start && j > start && aEnd > aMin && bEnd > bMin {
		r, n := utf8.DecodeLastRuneInString(a[:i])
		q, _ := utf8.DecodeLastRuneInString(b[:j])
		if r != q {
			break
		}
		i -= n
		j -= n
		aEnd -= utf16.RuneLen(r)
		bEnd -= utf16.RuneLen(r)
	}
	return b[start:j], ui.TextRange{Location: units, Length: aEnd - units}
}
