package terminal

import (
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"strings"
	"testing"
)

func TestKeyboardProtocol(t *testing.T) {
	cases := []struct {
		key  ui.KeyEvent
		app  bool
		want string
	}{
		{ui.KeyEvent{Key: "Up"}, false, "\x1b[A"}, {ui.KeyEvent{Key: "Up"}, true, "\x1bOA"},
		{ui.KeyEvent{Key: "Left", Ctrl: true}, true, "\x1b[1;5D"},
		{ui.KeyEvent{Key: "b", Alt: true}, false, "\x1bb"},
		{ui.KeyEvent{Key: "c", Ctrl: true}, false, "\x03"},
		{ui.KeyEvent{Key: "F1"}, false, "\x1bOP"}, {ui.KeyEvent{Key: "F12"}, false, "\x1b[24~"},
		{ui.KeyEvent{Key: "F5", Shift: true}, false, "\x1b[15;2~"},
		{ui.KeyEvent{Key: "Tab", Shift: true}, false, "\x1b[Z"},
	}
	for _, c := range cases {
		got, ok := encodeKey(c.key, c.app)
		if !ok || got != c.want {
			t.Fatalf("%+v got %q want %q", c.key, got, c.want)
		}
	}
	if _, ok := encodeKey(ui.KeyEvent{Key: "中"}, false); ok {
		t.Fatal("ordinary text duplicated")
	}
}
func TestTerminalNativeCompositionAndModes(t *testing.T) {
	screen, _ := NewScreen(40, 5)
	screen.Feed([]byte("\x1b[?1h\x1b[?2004h\x1b[2;4H"))
	surface, _ := ui.NewSurface(500, 200, ui.NewTheme(false))
	defer surface.Close()
	buffer := ui.NewTextBuffer("")
	var sent []string
	build := func() {
		if err := surface.Mount(View("term", screen, ViewOptions{InputBuffer: buffer, OnInput: func(b []byte) { sent = append(sent, string(b)) }})); err != nil {
			t.Fatal(err)
		}
	}
	build()
	surface.Focus("term")
	selected := ui.TextRange{Location: 2}
	if err := surface.EditNativeText("中文", ui.TextRange{Location: -1}, &selected); err != nil {
		t.Fatal(err)
	}
	if len(sent) != 0 {
		t.Fatal("preedit leaked")
	}
	build()
	if buffer.Composition() != "中文" {
		t.Fatal("preedit lost")
	}
	rect, ok := surface.NativeTextRect(0)
	if !ok || rect.X <= 0 || rect.Y <= 0 {
		t.Fatalf("anchor=%+v", rect)
	}
	if _, err := surface.Render(); err != nil {
		t.Fatal(err)
	}
	surface.EditNativeText("中文", ui.TextRange{Location: -1}, nil)
	surface.CommitComposition()
	if len(sent) != 1 || sent[0] != "中文" || buffer.String() != "" {
		t.Fatal(sent)
	}
	surface.EditNativeText("取消", ui.TextRange{Location: -1}, &selected)
	surface.CancelComposition()
	if len(sent) != 1 {
		t.Fatal("cancel leaked")
	}
	surface.Paste("a\nb")
	surface.Key(ui.KeyEvent{Key: "Up"})
	if len(sent) != 3 || sent[1] != "\x1b[200~a\nb\x1b[201~" || sent[2] != "\x1bOA" {
		t.Fatal(sent)
	}
	screen.Feed([]byte("\x1b[?1l\x1b[?2004l"))
	build()
	surface.Paste("x")
	surface.Key(ui.KeyEvent{Key: "Up"})
	if sent[3] != "x" || sent[4] != "\x1b[A" {
		t.Fatal(sent)
	}
}
func TestMarginsAndLineEditing(t *testing.T) {
	s, _ := NewScreen(5, 5)
	s.Feed([]byte("11111\r\n22222\r\n33333\r\n44444\r\n55555"))
	s.Feed([]byte("\x1b[2;4r\x1b[4;1H\n"))
	if got := strings.Split(s.Text(), "\n"); got[0] != "11111" || got[1] != "33333" || got[2] != "44444" || got[3] != "     " || got[4] != "55555" {
		t.Fatal(got)
	}
	if len(s.History()) != 0 {
		t.Fatal("regional scroll polluted history")
	}
	s.Feed([]byte("\x1b[2;1H\x1b[L"))
	if got := strings.Split(s.Text(), "\n"); got[1] != "     " || got[2] != "33333" || got[4] != "55555" {
		t.Fatal(got)
	}
	s.Feed([]byte("\x1b[M"))
	if got := strings.Split(s.Text(), "\n"); got[1] != "33333" {
		t.Fatal(got)
	}
	s.Feed([]byte("\x1b[2;1H\x1bM"))
	if got := strings.Split(s.Text(), "\n"); got[1] != "     " || got[2] != "33333" {
		t.Fatal(got)
	}
	s.Feed([]byte("\x1b[1;1Habcde\x1b[1;2H\x1b[P"))
	if got := strings.Split(s.Text(), "\n")[0]; got != "acde " {
		t.Fatal(got)
	}
}

func TestStatusRepliesBoundedAndDrained(t *testing.T) {
	s, _ := NewScreen(80, 24)
	s.Feed([]byte("\x1b[3;7H\x1b[6n\x1b[5n\x1b[?6n\x1b[c\x1b[>c"))
	want := "\x1b[3;7R\x1b[0n\x1b[?3;7R\x1b[?1;0c\x1b[>0;1;0c"
	if got := string(s.DrainResponses()); got != want {
		t.Fatalf("reply=%q want=%q", got, want)
	}
	if len(s.DrainResponses()) != 0 {
		t.Fatal("reply repeated")
	}
	s.Feed([]byte(strings.Repeat("\x1b[6n", 10000)))
	if len(s.DrainResponses()) > 16384 {
		t.Fatal("unbounded reply queue")
	}
}
