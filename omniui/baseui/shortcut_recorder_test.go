package baseui

import (
	"errors"
	"slices"
	"testing"
)

func TestShortcutRecorderKeyboardAndValidation(t *testing.T) {
	s := surface(t)
	var history []string
	state := ShortcutRecorderState{
		OnRecording: func(active bool) {
			if active {
				history = append(history, "begin")
			} else {
				history = append(history, "end")
			}
		},
		OnChange: func(k KeyShortcut) { history = append(history, k.Accelerator()) },
		Validate: func(k KeyShortcut) error {
			if k.Key == "W" {
				return errors.New("Window command")
			}
			return nil
		},
	}
	build := func() *Element {
		return Column("root", ShortcutRecorder("key", "Launcher", &state), Button("next", "Next", nil))
	}
	key := func(ev KeyEvent) {
		t.Helper()
		if err := s.Key(ev); err != nil {
			t.Fatal(err)
		}
		mount(t, s, build())
	}
	mount(t, s, build())
	if err := s.AccessibilityAction("key", "press", ""); err != nil {
		t.Fatal(err)
	}
	if !s.RecordingShortcut() {
		t.Fatal("accessibility press must focus")
	}
	for _, ev := range []KeyEvent{{Key: "x"}, {Key: "x", Shift: true}, {Key: "F8", Repeat: true}, {Key: "F8", Up: true}, {Key: "F13"}, {Key: "w", Super: true}} {
		key(ev)
	}
	item, _ := s.AccessibilityByID("key")
	if !item.Invalid || item.Description != "Window command" || !state.Recording() || state.Shortcut.Key != "" {
		t.Fatal(state, item)
	}
	key(KeyEvent{Key: "k", Shift: true, Super: true})
	item, _ = s.AccessibilityByID("key")
	if !slices.Equal(history, []string{"begin", "Shift+Super+K", "end"}) || item.Value != "Shift+Super+K" || item.Invalid || state.Recording() {
		t.Fatal(history, item)
	}
	key(KeyEvent{Key: "Enter"})
	key(KeyEvent{Key: "Escape"})
	if state.Recording() || state.Shortcut.Key != "K" {
		t.Fatal(state)
	}
	key(KeyEvent{Key: "Space"})
	key(KeyEvent{Key: "Space", Up: true})
	if !state.Recording() {
		t.Fatal(state)
	}
	key(KeyEvent{Key: "F10", Shift: true})
	if state.Shortcut.Accelerator() != "Shift+F10" {
		t.Fatal(state)
	}
	key(KeyEvent{Key: "Enter"})
	key(KeyEvent{Key: "Tab"})
	if state.Recording() || s.Focused() != "next" {
		t.Fatal(state, s.Focused())
	}
	key(KeyEvent{Key: "Tab", Shift: true})
	key(KeyEvent{Key: "Enter"})
	key(KeyEvent{Key: "Delete"})
	if state.Recording() || state.Shortcut.Key != "" {
		t.Fatal(state)
	}
}

func TestShortcutRecorderPointerAndLifetime(t *testing.T) {
	s := surface(t)
	state := ShortcutRecorderState{Shortcut: KeyShortcut{Key: "F3"}}
	var disabled, readOnly bool
	build := func() *Element {
		return Column("root", ShortcutRecorder("key", "Command", &state).ReadOnly(readOnly).Disabled(disabled).Width(240), Button("next", "Next", nil))
	}
	start := func() {
		t.Helper()
		mount(t, s, build())
		click(t, s, "key")
		mount(t, s, build())
		if !s.RecordingShortcut() {
			t.Fatal("failed to start")
		}
	}
	start()
	r, _ := s.Bounds("key/clear")
	for _, kind := range []string{"down", "up"} {
		if err := s.Pointer(PointerEvent{Kind: kind, X: r.X + r.W/2, Y: r.Y + r.H/2}); err != nil {
			t.Fatal(err)
		}
		mount(t, s, build())
	}
	if state.Recording() || state.Shortcut.Key != "F3" {
		t.Fatal("cancel cleared shortcut")
	}
	click(t, s, "key/clear")
	if state.Shortcut.Key != "" {
		t.Fatal("clear did not fire")
	}
	start()
	click(t, s, "next")
	if state.Recording() {
		t.Fatal("blur")
	}
	start()
	s.SetActive(false)
	if state.Recording() {
		t.Fatal("inactive window")
	}
	s.SetActive(true)
	start()
	disabled = true
	mount(t, s, build())
	click(t, s, "key")
	if state.Recording() {
		t.Fatal("disabled")
	}
	if item, ok := s.AccessibilityByID("key"); !ok || item.Description != "Record shortcut" {
		t.Fatal("stale recording prompt", item)
	}
	if _, ok := s.Bounds("key/clear"); ok {
		t.Fatal("cancel visible after recording stopped")
	}
	disabled = false
	start()
	readOnly = true
	mount(t, s, build())
	click(t, s, "key")
	if state.Recording() {
		t.Fatal("readonly")
	}
	readOnly = false
	start()
	mount(t, s, Column("empty"))
	if state.Recording() {
		t.Fatal("unmounted")
	}
	start()
	s.Close()
	if state.Recording() {
		t.Fatal("closed")
	}
}

func TestKeyShortcutRoundTrip(t *testing.T) {
	for _, s := range []string{"", "Ctrl+Plus", "Super+Shift+K", "F1", "Alt+Space", "Ctrl+Alt+Shift+Super+F12", "Ctrl+中"} {
		k, err := ParseKeyShortcut(s)
		if err != nil {
			t.Fatal(s, err)
		}
		next, err := ParseKeyShortcut(k.Accelerator())
		if err != nil || next != k {
			t.Fatal(k, next, err)
		}
	}
	for _, s := range []string{"Ctrl+Ctrl+S", "Key", "Shift+K", "F0", "F01", "F13", "Alt+", "Ctrl+Tab", "Esc", "Cmd+A"} {
		if _, err := ParseKeyShortcut(s); err == nil {
			t.Fatal("accepted", s)
		}
	}
}
