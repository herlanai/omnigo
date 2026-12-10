package terminal

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Title returns the most recent window title set by OSC 0 or OSC 2.
func (s *Screen) Title() string { return s.title }

func (s *Screen) finishString() {
	if s.mode == 'o' && !s.oscDiscard {
		code, title, found := strings.Cut(string(s.osc), ";")
		if found && (code == "0" || code == "2") && utf8.ValidString(title) && strings.IndexFunc(title, unicode.IsControl) < 0 {
			s.title = title
		}
	}
	s.mode = 0
	s.osc = s.osc[:0]
}
