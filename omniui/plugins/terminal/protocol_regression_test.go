package terminal

import (
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"strings"
	"testing"
)

func selectedTerminal(s *Screen) string {
	var sel SelectionState
	sel.SelectAll(s)
	return strings.TrimRight(sel.Text(), "\n")
}
func TestSoftWrapCopyAndResizeRoundTrip(t *testing.T) {
	s, _ := NewScreen(5, 3)
	s.Feed([]byte("abcdefghi\r\nNEXT"))
	if got := selectedTerminal(s); got != "abcdefghi\nNEXT" {
		t.Fatalf("copy %q", got)
	}
	for _, size := range [][2]int{{3, 3}, {9, 4}, {4, 2}, {12, 4}} {
		if err := s.Resize(size[0], size[1]); err != nil {
			t.Fatal(err)
		}
		if got := selectedTerminal(s); got != "abcdefghi\nNEXT" {
			t.Fatalf("resize %v copy %q", size, got)
		}
	}
	s.Feed([]byte("!"))
	if got := selectedTerminal(s); got != "abcdefghi\nNEXT!" {
		t.Fatalf("resized cursor %q", got)
	}
}
func TestWideAndCombiningWrapCopy(t *testing.T) {
	s, _ := NewScreen(5, 3)
	s.Feed([]byte("abcd中é😀"))
	if got := selectedTerminal(s); got != "abcd中é😀" {
		t.Fatalf("padding copied: %q", got)
	}
	for _, columns := range []int{3, 8, 4, 12} {
		s.Resize(columns, 4)
		if got := selectedTerminal(s); got != "abcd中é😀" {
			t.Fatalf("resize %d: %q", columns, got)
		}
		for i, c := range s.Cells() {
			if c.Continuation && (i%columns == 0 || s.cells[i-1].Width != 2) {
				t.Fatal("orphan wide cell")
			}
		}
	}
}
func TestDECSCUSRAndRenditionAcrossChunks(t *testing.T) {
	s, _ := NewScreen(10, 2)
	for n := 0; n <= 6; n++ {
		sequence := []byte{'\x1b', '[', byte('0' + n), ' ', 'q'}
		for _, b := range sequence {
			s.Feed([]byte{b})
		}
		shape, blink := s.CursorStyle()
		want := CursorBlock
		if n >= 3 && n <= 4 {
			want = CursorUnderline
		}
		if n >= 5 {
			want = CursorBar
		}
		if shape != want || blink != (n == 0 || n%2 == 1) {
			t.Fatalf("cursor style %d: %v %v", n, shape, blink)
		}
	}
	s.Feed([]byte("\x1b[3;4mA\x1b[23;24mB\x1b[?25l"))
	cells := s.Cells()
	if !cells[0].Italic || !cells[0].Underline || cells[1].Italic || cells[1].Underline {
		t.Fatal("SGR style")
	}
	_, _, visible := s.Cursor()
	if visible {
		t.Fatal("hidden cursor")
	}
	s.Feed([]byte("\x1bc"))
	shape, blink := s.CursorStyle()
	if shape != CursorBlock || !blink {
		t.Fatal("reset cursor")
	}
}
func TestTerminalControlDigitKeys(t *testing.T) {
	for key, want := range map[string]string{"3": "\x1b", "4": "\x1c", "5": "\x1d", "6": "\x1e", "7": "\x1f"} {
		got, ok := encodeKey(ui.KeyEvent{Key: key, Ctrl: true}, false)
		if !ok || got != want {
			t.Fatalf("Ctrl-%s got %q", key, got)
		}
	}
}

func TestEmojiPresentationWidthAcrossChunks(t *testing.T) {
	s, _ := NewScreen(4, 3)
	for _, part := range []string{"abc❤", "\ufe0f", "X", "1", "\ufe0f", "\u20e3"} {
		s.Feed([]byte(part))
	}
	if got := selectedTerminal(s); got != "abc❤️X1️⃣" {
		t.Fatalf("emoji promotion lost text %q", got)
	}
	for _, row := range append(s.History(), s.cells[:4], s.cells[4:8], s.cells[8:]) {
		for i, c := range row {
			if strings.Contains(c.Combining, "\ufe0f") && !c.Continuation && c.Width != 2 {
				t.Fatalf("emoji width at %d: %+v", i, c)
			}
		}
	}
	s.Resize(8, 3)
	if got := selectedTerminal(s); got != "abc❤️X1️⃣" {
		t.Fatal("emoji resize", got)
	}
}

func TestAlternateRestorePendingWrapAndResize(t *testing.T) {
	s, _ := NewScreen(4, 3)
	s.Feed([]byte("abcd\x1b[?1049hALT\x1b[?1049lX"))
	if got := selectedTerminal(s); got != "abcdX" {
		t.Fatal("alternate lost pending wrap", got)
	}
	s.Feed([]byte("\x1b[?1049hDRAW"))
	s.Resize(3, 3)
	s.Feed([]byte("\x1b[?1049lY"))
	if got := selectedTerminal(s); got != "abcdXY" {
		t.Fatal("alternate resize lost main buffer", got)
	}
}

func TestAlternateSelectionExcludesMainHistory(t *testing.T) {
	s, _ := NewScreen(6, 2)
	s.Feed([]byte("old\r\nmain\r\nshell"))
	if len(s.History()) == 0 {
		t.Fatal("fixture missing history")
	}
	s.Feed([]byte("\x1b[?1049hTUI"))
	if got := selectedTerminal(s); got != "TUI" {
		t.Fatal("main history leaked into alternate copy", got)
	}
	s.Feed([]byte("\x1b[?1049l"))
	if got := selectedTerminal(s); !strings.Contains(got, "old\nmain\nshell") {
		t.Fatal("main history lost", got)
	}
}
