package mobile

import (
	"errors"
	"unicode"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

// Hardware keyboard input is independent of the platform's virtual keyboard.
func (c *canvas) hardwareInput(ev ui.KeyEvent, char rune) error {
	if c.closed {
		return errors.New("mobile: closed")
	}
	if !c.active || c.surface == nil {
		return nil
	}
	if ev.Key == "" && unicode.IsPrint(char) {
		ev.Key = string(char)
	}
	if ev.Key == "" {
		return nil
	}
	if err := c.surface.Key(ev); err != nil {
		return err
	}
	if !ev.Up && !ev.Command && unicode.IsPrint(char) {
		if err := c.surface.TextInput(string(char)); err != nil {
			return err
		}
	}
	return c.mount()
}
