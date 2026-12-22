package baseui

// NativeTextTraits reports the keyboard configuration for the focused input.
// Hosts must also check NativeTextState.Editable before presenting a keyboard.
func (s *Surface) NativeTextTraits() (multiline, secure bool) {
	item, ok := s.enabled(s.focus)
	if !ok || item.element.buffer == nil {
		return false, false
	}
	return item.element.kind == TextareaKind, item.element.password
}
