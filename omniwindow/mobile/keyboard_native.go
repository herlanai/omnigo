//go:build ios || android

package mobile

import (
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"golang.org/x/mobile/event/key"
)

var actions = map[key.Code]string{
	key.CodeRightArrow: "Right", key.CodeLeftArrow: "Left", key.CodeDownArrow: "Down", key.CodeUpArrow: "Up",
	key.CodeHome: "Home", key.CodeEnd: "End", key.CodePageDown: "PageDown", key.CodePageUp: "PageUp",
	key.CodeDeleteForward: "Delete", key.CodeDeleteBackspace: "Backspace", key.CodeReturnEnter: "Enter", key.CodeEscape: "Escape", key.CodeSpacebar: "Space", key.CodeTab: "Tab",
}

func (c *canvas) keyEvent(e key.Event) error {
	ctrl, meta := e.Modifiers&key.ModControl != 0, e.Modifiers&key.ModMeta != 0
	ev := ui.KeyEvent{Key: actions[e.Code], Repeat: e.Direction == key.DirNone, Up: e.Direction == key.DirRelease, Ctrl: ctrl, Super: meta, Command: ctrl || meta, Shift: e.Modifiers&key.ModShift != 0, Alt: e.Modifiers&key.ModAlt != 0}
	return c.hardwareInput(ev, e.Rune)
}
