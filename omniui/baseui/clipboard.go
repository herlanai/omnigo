package baseui

// CopySelection exposes committed selected text to a platform clipboard
// adapter. It never performs OS calls and does not export IME preedit text.
func (s *Surface) CopySelection() (string, bool) {
	if s.closed {
		return "", false
	}
	item, ok := s.enabled(s.focus)
	if !ok || item.element.password {
		return "", false
	}
	if item.element.onCopySelection != nil {
		text := item.element.onCopySelection()
		return text, text != ""
	}
	if item.element.buffer == nil {
		return "", false
	}
	text := item.element.buffer.Selected()
	return text, text != ""
}

// CutSelection returns text only if the focused input can be edited. Platform
// adapters should write the returned text only when ok is true and err is nil.
func (s *Surface) CutSelection() (text string, ok bool, err error) {
	if s.closed {
		return "", false, nil
	}
	item, available := s.enabled(s.focus)
	if !available || item.element.buffer == nil || item.element.password || item.element.readOnly || item.element.buffer.Composition() != "" {
		return "", false, nil
	}
	text = item.element.buffer.Selected()
	if text == "" {
		return "", false, nil
	}
	err = guarded(func() { s.replaceInput(item.element, "") })
	return text, true, err
}

// Paste uses the normal editing path, including single-line normalization,
// OTP digit filtering, read-only checks, limits and one undo step.
func (s *Surface) Paste(text string) error {
	item, ok := s.enabled(s.focus)
	if s.closed || !ok || item.element.readOnly {
		return nil
	}
	if item.element.onPaste != nil {
		s.touch()
		return guarded(func() { item.element.onPaste(text) })
	}
	return s.TextInput(text)
}

// OnPaste distinguishes clipboard paste from committed typing, for external
// controls with paste protocols. Normal inputs keep their existing edit path.
func (e *Element) OnPaste(fn func(string)) *Element { e.onPaste = fn; return e }

// OnCopySelection exposes the committed selection of a custom control to the
// native clipboard. Disabled controls and password fields never export text.
func (e *Element) OnCopySelection(fn func() string) *Element { e.onCopySelection = fn; return e }
