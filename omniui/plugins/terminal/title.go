package terminal

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Title returns the most recent window title set by OSC 0 or OSC 2.
func (s *Screen) Title() string { return s.title }

func (s *Screen) finishString() {
	if s.mode == 'o' {
		code, title, found := strings.Cut(string(s.osc), ";")
		if code == "8" && found {
			s.activeLink = nil
			if _, target, ok := strings.Cut(title, ";"); ok && !s.oscDiscard && webTarget(target) {
				s.activeLink = &target
			}
		}
		if !s.oscDiscard && found && (code == "0" || code == "2") && utf8.ValidString(title) && strings.IndexFunc(title, unicode.IsControl) < 0 {
			s.title = title
		}
	}
	s.mode = 0
	s.osc = s.osc[:0]
}
