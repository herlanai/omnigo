package baseui

import "testing"

func TestPopoverAllowAnchorFocus(t *testing.T) {
	s := surface(t)
	b := NewTextBuffer("")
	build := func(allow bool) *Element {
		return Column("form", Input("query", "Query", b), Button("other", "Other", nil),
			Popover("pop", "query", true, nil, Button("opt", "Option", nil)).AutoFocus("query").AllowAnchorFocus(allow))
	}
	mount(t, s, build(true))
	if s.focus != "query" || s.Focus("other") {
		t.Fatal("scope", s.focus)
	}
	if err := s.TextInput("A"); err != nil || b.String() != "A" {
		t.Fatal(err, b.String())
	}
	mount(t, s, build(false))
	if s.Focus("query") || !s.Focus("opt") {
		t.Fatal("scope was not restored")
	}
}
