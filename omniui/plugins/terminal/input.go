package terminal

import (
	"fmt"
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"strings"
	"unicode/utf8"
)

// encodeKey implements the conventional xterm keyboard subset. Ordinary text
// remains on the text-input path so native IME commits are never duplicated.
func encodeKey(ev ui.KeyEvent, application bool) (string, bool) {
	if ev.Up || ev.Command || ev.Super {
		return "", false
	}
	modifier := 1
	if ev.Shift {
		modifier++
	}
	if ev.Alt {
		modifier += 2
	}
	if ev.Ctrl {
		modifier += 4
	}
	final := map[string]string{"Up": "A", "Down": "B", "Right": "C", "Left": "D", "Home": "H", "End": "F", "F1": "P", "F2": "Q", "F3": "R", "F4": "S"}[ev.Key]
	if final != "" {
		if modifier > 1 {
			return fmt.Sprintf("\x1b[1;%d%s", modifier, final), true
		}
		prefix := "\x1b["
		if application || strings.HasPrefix(ev.Key, "F") {
			prefix = "\x1bO"
		}
		return prefix + final, true
	}
	tilde := map[string]int{"Insert": 2, "Delete": 3, "PageUp": 5, "PageDown": 6, "F5": 15, "F6": 17, "F7": 18, "F8": 19, "F9": 20, "F10": 21, "F11": 23, "F12": 24}[ev.Key]
	if tilde != 0 {
		if modifier > 1 {
			return fmt.Sprintf("\x1b[%d;%d~", tilde, modifier), true
		}
		return fmt.Sprintf("\x1b[%d~", tilde), true
	}
	value := keySequences[ev.Key]
	if ev.Key == "Tab" && ev.Shift {
		return "\x1b[Z", true
	}
	if ev.Ctrl {
		switch strings.ToUpper(ev.Key) {
		case " ", "2", "@":
			value = "\x00"
		case "3", "4", "5", "6", "7":
			value = string([]byte{ev.Key[0] - '3' + 27})
		case "?", "8":
			value = "\x7f"
		default:
			if len(ev.Key) == 1 {
				k := strings.ToUpper(ev.Key)[0]
				if k >= '@' && k <= '_' {
					value = string([]byte{k - '@'})
				}
			}
		}
	}
	if value == "" && ev.Alt && utf8.RuneCountInString(ev.Key) == 1 {
		value = ev.Key
		if ev.Shift {
			value = strings.ToUpper(value)
		}
	}
	if value == "" {
		return "", false
	}
	if ev.Alt {
		value = "\x1b" + value
	}
	return value, true
}
