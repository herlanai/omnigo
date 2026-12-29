package markdown

import (
	"strings"
	"testing"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

func TestFootnoteRoundTripAndRepeatedReferences(t *testing.T) {
	source := "First[^x] and [elsewhere](https://example.org).\n\n" + strings.Repeat("An intervening paragraph.\n\n", 18) + "Second[^x].\n\n" + strings.Repeat("More content.\n\n", 18) + "[^x]: A note with a [link](https://example.net).\n"
	for _, dark := range []bool{false, true} {
		surface, _ := ui.NewSurface(340, 150, ui.NewTheme(dark))
		defer surface.Close()
		scroll := &ui.ScrollState{}
		var state State
		var opened []string
		mount := func(text string, readOnly bool) {
			t.Helper()
			root, err := state.View("md", text, Options{OnLink: func(u string) { opened = append(opened, u) }})
			if err != nil {
				t.Fatal(err)
			}
			if err := surface.Mount(ui.ScrollArea("doc", scroll, root.ReadOnly(readOnly)).Height(150)); err != nil {
				t.Fatal(err)
			}
		}
		key := func(name string) {
			t.Helper()
			if err := surface.Key(ui.KeyEvent{Key: name}); err != nil {
				t.Fatal(err)
			}
		}
		mount(source, false)
		first, second, back := "md/0", "md/19", "md/38/0/body/0"
		if !surface.Focus(second) {
			t.Fatal("focus")
		}
		middle := scroll.Y
		key("Enter")
		mount(source, false)
		if surface.Focused() != back || scroll.Y <= middle || state.rich[back].Link != 2 {
			t.Fatal("second reference did not reveal its backlink", surface.Focused(), middle, scroll.Y)
		}
		if _, err := surface.Render(); err != nil {
			t.Fatal(err)
		}
		key("Enter")
		mount(source, false)
		if surface.Focused() != second || scroll.Y <= 0 {
			t.Fatal("return", surface.Focused(), scroll.Y)
		}
		key("Enter")
		mount(source, false)
		key("Left")
		key("Enter")
		mount(source, false)
		if surface.Focused() != first || scroll.Y > 1 || len(opened) != 0 {
			t.Fatal(surface.Focused(), scroll.Y, opened)
		}
		key("Right")
		key("Enter")
		if len(opened) != 1 || opened[0] != "https://example.org" {
			t.Fatal(opened)
		}
		key("Home")
		mount(source, true)
		key("Enter")
		if state.jump.doc != nil {
			t.Fatal("read-only activated link")
		}
		mount(source, false)
		key("Enter")
		mount("Changed[^x].\n\n[^x]: A different note.", false)
		if surface.Focused() != first || state.jump.doc != nil {
			t.Fatal("stale document jump", surface.Focused())
		}
	}
}

func TestFootnotesWithoutExternalLinkHandler(t *testing.T) {
	if SafeLink("reference:1-1") || SafeLink("footnote:1-1") {
		t.Fatal("reserved internal destinations accepted from source")
	}
	var state State
	s, _ := ui.NewSurface(350, 150, ui.NewTheme(false))
	defer s.Close()
	scroll := &ui.ScrollState{}
	source := "[^a] " + strings.Repeat("words ", 300) + "[^a]\n\n[^a]: A footnote.\n"
	mount := func() {
		t.Helper()
		root, err := state.View("doc", source, Options{})
		if err != nil {
			t.Fatal(err)
		}
		if err = s.Mount(ui.ScrollArea("reader", scroll, root).Height(150)); err != nil {
			t.Fatal(err)
		}
	}
	mount()
	if !s.Focus("doc/0") {
		t.Fatal("no focus")
	}
	if err := s.Key(ui.KeyEvent{Key: "End"}); err != nil || scroll.Y < 200 {
		t.Fatal("last fragment", err, scroll.Y)
	}
	if err := s.Key(ui.KeyEvent{Key: "Enter"}); err != nil {
		t.Fatal(err)
	}
	mount()
	if s.Focused() == "doc/0" {
		t.Fatal("missing forward link")
	}
	if err := s.Key(ui.KeyEvent{Key: "Enter"}); err != nil {
		t.Fatal(err)
	}
	mount()
	if s.Focused() != "doc/0" || state.rich["doc/0"].Link != 1 || scroll.Y < 200 {
		t.Fatal("did not return to exact reference in a long paragraph", s.Focused(), scroll.Y)
	}
	if err := s.Key(ui.KeyEvent{Key: "Home"}); err != nil || scroll.Y > 1 {
		t.Fatal("first fragment", err, scroll.Y)
	}
}
