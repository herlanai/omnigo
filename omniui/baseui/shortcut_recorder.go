package baseui

import (
	"errors"
	"runtime"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// KeyShortcut uses physical modifiers. The zero value means no shortcut.
type KeyShortcut struct {
	Key                     string
	Ctrl, Alt, Shift, Super bool
}

// Accelerator is the portable settings representation.
func (k KeyShortcut) Accelerator() string {
	if k.Key == "" {
		return ""
	}
	var text strings.Builder
	if k.Ctrl {
		text.WriteString("Ctrl+")
	}
	if k.Alt {
		text.WriteString("Alt+")
	}
	if k.Shift {
		text.WriteString("Shift+")
	}
	if k.Super {
		text.WriteString("Super+")
	}
	if k.Key == "+" {
		text.WriteString("Plus")
	} else {
		text.WriteString(k.Key)
	}
	return text.String()
}

// ParseKeyShortcut accepts accelerators emitted for valid recorded keys.
func ParseKeyShortcut(text string) (KeyShortcut, error) {
	if text == "" {
		return KeyShortcut{}, nil
	}
	var k KeyShortcut
	parts := strings.Split(text, "+")
	k.Key = parts[len(parts)-1]
	if k.Key == "Plus" {
		k.Key = "+"
	}
	for _, part := range parts[:len(parts)-1] {
		var flag *bool
		switch part {
		case "Ctrl":
			flag = &k.Ctrl
		case "Alt":
			flag = &k.Alt
		case "Shift":
			flag = &k.Shift
		case "Super":
			flag = &k.Super
		}
		if flag == nil || *flag {
			return KeyShortcut{}, errors.New("baseui: invalid shortcut modifier")
		}
		*flag = true
	}
	if !k.recordable() {
		return KeyShortcut{}, errors.New("baseui: invalid shortcut key")
	}
	return k, nil
}

func (k KeyShortcut) recordable() bool {
	if len(k.Key) > 1 && k.Key[0] == 'F' {
		n, err := strconv.Atoi(k.Key[1:])
		return err == nil && n >= 1 && n <= 12 && strconv.Itoa(n) == k.Key[1:]
	}
	if !k.Ctrl && !k.Alt && !k.Super {
		return false
	}
	switch k.Key {
	case "Enter", "Space", "Home", "End", "Left", "Right", "Up", "Down", "PageDown", "PageUp":
		return true
	}
	r, n := utf8.DecodeRuneInString(k.Key)
	return n == len(k.Key) && r != utf8.RuneError && unicode.IsPrint(r) && !unicode.IsSpace(r)
}

// ShortcutRecorderState is UI-owned. Validate may reject an application or
// menu conflict. OnChange runs only on user edits and before recording ends.
type ShortcutRecorderState struct {
	Shortcut    KeyShortcut
	Placeholder string
	Validate    func(KeyShortcut) error
	OnChange    func(KeyShortcut)
	OnRecording func(bool)
	recording   bool
	message     string
}

func (s *ShortcutRecorderState) Recording() bool { return s.recording }
func (s *ShortcutRecorderState) setRecording(active bool) {
	if s.recording == active {
		return
	}
	s.recording = active
	s.message = ""
	if s.OnRecording != nil {
		s.OnRecording(active)
	}
}

func (s *ShortcutRecorderState) commit(k KeyShortcut) {
	if k == s.Shortcut {
		s.setRecording(false)
		return
	}
	if k.Key != "" && s.Validate != nil {
		if err := s.Validate(k); err != nil {
			s.message = err.Error()
			return
		}
	}
	s.Shortcut = k
	defer s.setRecording(false)
	if s.OnChange != nil {
		s.OnChange(k)
	}
}

func (s *ShortcutRecorderState) key(ev KeyEvent) {
	if ev.Up || ev.Repeat {
		return
	}
	switch ev.Key {
	case "Escape", "Tab":
		s.setRecording(false)
		return
	case "Delete", "Backspace":
		s.commit(KeyShortcut{})
		return
	}
	k := KeyShortcut{Key: ev.Key, Shift: ev.Shift, Ctrl: ev.Ctrl, Alt: ev.Alt, Super: ev.Super}
	if ev.Command && !ev.Super && !ev.Ctrl {
		if runtime.GOOS == "darwin" {
			k.Super = true
		} else {
			k.Ctrl = true
		}
	}
	if len(k.Key) == 1 {
		k.Key = strings.ToUpper(k.Key)
	}
	if k.recordable() {
		s.commit(k)
	}
}

// ShortcutRecorder records delivered key events while focused. It does not
// register global shortcuts or override combinations reserved by the system.
func ShortcutRecorder(id, label string, state *ShortcutRecorderState) *Element {
	if state == nil {
		panic("baseui: nil shortcut recorder state")
	}
	field := Button(id, "", func() { state.setRecording(true) }).Variant(Outline).Grow(1).Label(label)
	field.shortcut = state
	field.OnBlur(func() { state.setRecording(false) })
	clear := Button(id+"/clear", "", func() {
		if state.recording {
			state.setRecording(false)
		} else {
			state.commit(KeyShortcut{})
		}
	}).Variant(Outline).Width(30)
	clear.removeMark = true
	clear.skipTab = true
	state.describe(field, clear)
	return ButtonGroup(id+"/group", label, field, clear)
}

func (state *ShortcutRecorderState) describe(field, clear *Element) {
	text := state.Shortcut.Accelerator()
	if text == "" {
		text = state.Placeholder
	}
	if text == "" {
		text = "Record shortcut"
	}
	clearLabel := "Clear"
	if state.recording {
		text = "Press shortcut"
		clearLabel = "Cancel"
		if state.message != "" {
			text = state.message
		}
	}
	field.text = text
	field.Description(text).Invalid(state.message != "")
	clear.Label(clearLabel).Hidden(!state.recording && state.Shortcut.Key == "")
}

// A rebuild can make a recording field read-only, disabled or out of scope.
// Cancel after successful mount and replace the stale prompt in this frame.
func (s *Surface) reconcileRecorder(id string, old *ShortcutRecorderState) error {
	if !old.recording || s.activeRecorder() == old {
		return nil
	}
	if err := guarded(func() { old.setRecording(false) }); err != nil {
		return err
	}
	i, fieldOK := s.index[id]
	j, clearOK := s.index[id+"/clear"]
	if fieldOK && clearOK && s.entries[i].element.shortcut == old {
		field, clear := s.entries[i].element, s.entries[j].element
		old.describe(field, clear)
		field.joinEnd = !clear.hidden
		s.relayout()
	}
	return nil
}

// RecordingShortcut lets the host route delivered keys to the recorder
// before dispatching application commands and clipboard shortcuts.
func (s *Surface) RecordingShortcut() bool { return s.activeRecorder() != nil }

func (s *Surface) activeRecorder() *ShortcutRecorderState {
	if s.focus != "" {
		if item, ok := s.enabled(s.focus); ok && !item.element.readOnly {
			if r := item.element.shortcut; r != nil && r.recording {
				return r
			}
		}
	}
	return nil
}

func (s *Surface) cancelRecording() {
	if r := s.activeRecorder(); r != nil {
		r.setRecording(false)
	}
}
