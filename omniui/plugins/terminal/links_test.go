package terminal

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

func TestConcealedTextAcrossCopyCursorAndHistory(t *testing.T) {
	screen, _ := NewScreen(10, 2)
	feed := func(s string) {
		for _, b := range []byte(s) {
			if err := screen.Feed([]byte{b}); err != nil {
				t.Fatal(err)
			}
		}
	}
	feed("a\x1b[4;8m中é\x1b[28mb\x1b[8mc\x1b[0md")
	if !strings.HasPrefix(screen.Text(), "a中ébcd") || !strings.HasPrefix(screen.VisibleText(), "a   b d") {
		t.Fatal(screen.Text(), screen.VisibleText())
	}
	state := &SelectionState{}
	state.SelectAll(screen)
	if state.Text() != "a中ébcd\n" {
		t.Fatal("raw", state.Text())
	}
	state.CopyVisibleOnly = true
	if state.Text() != "abd\n" {
		t.Fatal("visible", state.Text())
	}
	feed("\x1b[1;2H")
	for _, dark := range []bool{false, true} {
		s, _ := ui.NewSurface(240, 90, ui.NewTheme(dark))
		defer s.Close()
		if err := s.Mount(View("term", screen, ViewOptions{Selection: state})); err != nil {
			t.Fatal(err)
		}
		a, ok := s.AccessibilityByID("term")
		if !ok || a.Description != screen.VisibleText() {
			t.Fatal(a.Description)
		}
		s.Focus("term")
		if copy, ok := s.CopySelection(); !ok || copy != "abd\n" {
			t.Fatal("clipboard", copy)
		}
		img, err := s.Render()
		if err != nil {
			t.Fatal(err)
		}
		// A concealed wide glyph under the active block cursor must look
		// exactly like an empty wide cell, including underlines.
		plain, _ := NewScreen(10, 2)
		plain.cells = screen.Cells()
		plain.x, plain.y = screen.x, screen.y
		for i := range plain.cells {
			cell := &plain.cells[i]
			if cell.Concealed {
				cell.Rune, cell.Combining, cell.Underline, cell.Concealed = ' ', "", false, false
			}
		}
		if err = s.Mount(View("term", plain, ViewOptions{Selection: state})); err != nil {
			t.Fatal(err)
		}
		ref, err := s.Render()
		if err != nil || !bytes.Equal(img.Pix, ref.Pix) {
			t.Fatal("concealed glyph rendered", dark, err)
		}
	}
	state.CopyVisibleOnly = false
	feed("\x1b[2;1Hsecond\r\nlast")
	if err := screen.Resize(6, 2); err != nil {
		t.Fatal(err)
	}
	state.SelectAll(screen)
	if !strings.Contains(state.Text(), "a中ébcd") {
		t.Fatal(state.Text())
	}
	state.CopyVisibleOnly = true
	if !strings.Contains(state.Text(), "abd") || strings.Contains(state.Text(), "中") {
		t.Fatal("history", state.Text())
	}
}

func hitLink(l *LinkState, g grid, column, row int) Link {
	return l.at(g, ui.Rect{W: float64(g.columns), H: float64(g.rows)}, 1, 1, float64(column)+0.5, float64(row)+0.5)
}

func TestTerminalLinkDetectionAndRemount(t *testing.T) {
	const target = "https://example.org/doc_(v2)"
	screen, _ := NewScreen(10, 2)
	screen.Feed([]byte("(" + target + ").\r\nnext"))
	first := screen.viewGrid(true)
	links := &LinkState{}
	for _, p := range [][2]int{{1, 0}, {3, 1}, {5, 2}} {
		got := hitLink(links, first, p[0], p[1])
		if got.Target != target || len(got.Spans) != 3 || got.Spans[0] != (LinkSpan{0, 1, 10}) {
			t.Fatal(p, got)
		}
	}
	if hitLink(links, first, 0, 0).Target != "" {
		t.Fatal("punctuation is a link")
	}
	screen.Feed([]byte("\x1bc"))
	// Old frames must not see writes or history eviction.
	if hitLink(links, first, 3, 1).Target != target {
		t.Fatal("modified retained frame")
	}
	const explicit = "https://example.org/另一个"
	for _, b := range []byte("\x1b]8;id=1;" + explicit + "\x1b\\中\x1b[0m link\x1b]8;;\a!") {
		screen.Feed([]byte{b})
	}
	osc := screen.viewGrid(true)
	if got := hitLink(links, osc, 1, 0); got.Target != explicit || !slices.Equal(got.Spans, []LinkSpan{{0, 0, 7}}) {
		t.Fatal(got)
	}
	if hitLink(links, osc, 7, 0).Target != "" {
		t.Fatal("link not closed")
	}
	if err := screen.Resize(4, 2); err != nil {
		t.Fatal(err)
	}
	if got := hitLink(links, screen.viewGrid(true), 1, 1); got.Target != explicit || len(got.Spans) != 2 {
		t.Fatal("reflow", got)
	}
	for _, bad := range []string{"https://", "file:///tmp/a", "javascript:alert(1)", "https://a@b", "https://x/a b", "https://x/" + strings.Repeat("a", 1050)} {
		screen.Feed([]byte("\x1bc\x1b]8;;" + target + "\a\x1b]8;;" + bad + "\aNO\x1b]8;;\a"))
		if got := hitLink(links, screen.viewGrid(false), 0, 0); got.Target != "" {
			t.Fatal("invalid target", got)
		}
	}
}

func TestTerminalLinkProviderAndInteraction(t *testing.T) {
	screen, _ := NewScreen(20, 3)
	screen.Feed([]byte("中a\x1b[8mx\x1b[0m\r\n  b\r\nhttps://example.org"))
	links := &LinkState{}
	g := screen.viewGrid(false)
	for _, spans := range [][]LinkSpan{
		nil, {{0, -1, 1}}, {{0, 0, 1}}, {{0, 1, 2}}, {{0, 0, 4}},
		{{0, 0, 2}, {0, 1, 2}}, {{1, 2, 3}, {0, 0, 2}}, {{0, 0, 21}},
		{{1, 2, 3}}, {{0, 0, 2}, {3, 0, 1}}, {{0, 0, 2}, {1, 3, 3}},
	} {
		links.Resolve = func(q LinkQuery) (Link, bool) { return Link{"/tmp/a", spans}, true }
		if got := hitLink(links, g, 1, 0); got.Target != "" {
			t.Fatal("accepted invalid spans", got)
		}
	}
	var opened []Link
	links.OnOpen = func(hit Link) { opened = append(opened, hit) }
	shared := []LinkSpan{{0, 0, 3}, {1, 2, 3}}
	links.Resolve = func(q LinkQuery) (Link, bool) {
		if q.Row != 0 || q.Column != 0 {
			return Link{}, false
		}
		if c, ok := q.Cell(0, 0); !ok || c.Rune != '中' || q.Columns != 20 || q.Rows != 3 {
			t.Fatal(q.Column, q.Row)
		}
		if _, ok := q.Cell(3, 0); ok {
			t.Fatal("concealed cell exposed")
		}
		if _, ok := q.Cell(20, 0); ok {
			t.Fatal("out of bounds")
		}
		return Link{"/tmp/中 a", shared}, true
	}
	links.CustomOnly = true
	if got := hitLink(links, g, 2, 2); got.Target != "" {
		t.Fatal("should not detect", got)
	}
	links.CustomOnly = false
	s, _ := ui.NewSurface(320, 100, ui.NewTheme(true))
	defer s.Close()
	selection := &SelectionState{}
	mount := func(disabled, readonly bool) {
		if err := s.Mount(View("term", screen, ViewOptions{Selection: selection, Links: links, OnInput: func([]byte) { t.Fatal("sent PTY input") }}).Disabled(disabled).ReadOnly(readonly)); err != nil {
			t.Fatal(err)
		}
	}
	advance, height, _ := ui.MonospaceFamilyMetrics("", 13)
	point := func(kind string, x, y float64, cmd bool) {
		if err := s.Pointer(ui.PointerEvent{X: x * advance, Y: y * height, Kind: kind, Command: cmd}); err != nil {
			t.Fatal(err)
		}
	}
	mount(false, false)
	before, err := s.Render()
	if err != nil {
		t.Fatal(err)
	}
	point("move", 1.2, 0.5, false)
	after, err := s.Render()
	if err != nil || bytes.Equal(before.Pix, after.Pix) {
		t.Fatal("no hover", err)
	}
	point("down", 1.2, 0.5, true)
	mount(false, false)
	point("up", 1.2, 0.5, true)
	shared[1].Start = 1
	if len(opened) != 1 || opened[0].Target != "/tmp/中 a" || opened[0].Spans[1].Start != 2 {
		t.Fatal(opened)
	}
	point("down", 0, 0.5, false)
	point("up", 3, 0.5, false)
	if got, ok := s.CopySelection(); !ok || got != "中a" {
		t.Fatal("drag selection", got)
	}
	point("down", 3.2, 2.5, true)
	point("move", 5.2, 2.5, true)
	point("up", 3.2, 2.5, true)
	point("down", 3.2, 2.5, true)
	point("cancel", 3.2, 2.5, true)
	point("up", 3.2, 2.5, true)
	point("down", 3.2, 2.5, true)
	point("up", 3.2, 2.5, false)
	mount(true, false)
	point("down", 3.2, 2.5, true)
	point("up", 3.2, 2.5, true)
	mount(false, true)
	point("down", 3.2, 2.5, true)
	point("up", 3.2, 2.5, true)
	mount(false, false)
	point("down", 3.2, 2.5, true)
	screen.Feed([]byte("\rhttps://example.net"))
	mount(false, false)
	point("up", 3.2, 2.5, true)
	if len(opened) != 1 {
		t.Fatal("unexpected open", opened)
	}
	point("down", 3.2, 2.5, true)
	point("up", 3.2, 2.5, true)
	if len(opened) != 2 || opened[1].Target != "https://example.net" || selection.Text() != "中a" {
		t.Fatal(opened, selection.Text())
	}
}

func TestScrollbackPreservesBlankAndStyledCells(t *testing.T) {
	s, _ := NewScreen(20, 2)
	s.Feed([]byte("one  \r\n\r\n\x1b[44m\x1b[2K\x1b[0m\r\nend\r\n"))
	rows := s.History()
	if len(rows) != 3 || len(rows[0]) != 20 || rows[0][4].Width != 1 || rows[0][19] != (Cell{Rune: ' '}) || len(rows[1]) != 20 || rows[1][19] != (Cell{Rune: ' '}) || rows[2][19].Background.A == 0 {
		t.Fatal(rows)
	}
	if got := selectedTerminal(s); got != "one\n\n\nend" {
		t.Fatal(got)
	}
	if err := s.Resize(11, 3); err != nil {
		t.Fatal(err)
	}
	if got := selectedTerminal(s); got != "one\n\n\nend" {
		t.Fatal("reflow", got)
	}
}
