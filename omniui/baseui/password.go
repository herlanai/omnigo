package baseui

import "strings"

// Password conceals an input value in rendering and accessibility snapshots.
func (e *Element) Password(value bool) *Element { e.password = value; return e }
func maskPassword(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r == '\n' {
			b.WriteRune(r)
		} else {
			b.WriteRune('•')
		}
	}
	return b.String()
}

func inputDisplay(e *Element, text string) string {
	if e.password {
		return maskPassword(text)
	}
	return text
}
