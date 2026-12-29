package baseui

// InputMethodEnabled controls marked-text composition for an Input or
// Textarea. Disabling it leaves direct TextInput, paste, selection and
// keyboard editing enabled. A mobile host may require a native keyboard.
func (e *Element) InputMethodEnabled(enabled bool) *Element {
	if e.kind != InputKind && e.kind != TextareaKind {
		panic("baseui: InputMethodEnabled requires Input or Textarea")
	}
	e.noInputMethod = !enabled
	return e
}

func (e *Element) acceptsComposition() bool {
	return e.buffer != nil && !e.readOnly && !e.noInputMethod &&
		(e.codeConfig == nil || !e.codeConfig.NoInputMethod)
}

// NativeTextTraits reports the keyboard configuration for the focused input.
// Hosts must also check NativeTextState.Editable before presenting a keyboard.
func (s *Surface) NativeTextTraits() (multiline, secure bool) {
	item, ok := s.enabled(s.focus)
	if !ok || item.element.buffer == nil {
		return false, false
	}
	return item.element.kind == TextareaKind, item.element.password
}
