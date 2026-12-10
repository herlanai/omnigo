package terminal

import (
	"strings"
	"testing"
)

func TestOSCTitle(t *testing.T) {
	s, _ := NewScreen(20, 3)
	for _, tc := range []struct{ in, title string }{
		{"\x1b]2;终端\x1b", ""}, {"\\", "终端"},
		{"\x1b]0;a;b\a", "a;b"}, {"\x1b]1;icon\a", "a;b"},
		{"\x1bP2;ignore\x1b\\", "a;b"}, {"\x1b]2;bad\nvalue\a", "a;b"},
		{"\x1b]2;" + strings.Repeat("a", 2048) + "\a", "a;b"},
		{"\x1b]2;\a", ""},
	} {
		if err := s.Feed([]byte(tc.in)); err != nil {
			t.Fatal(err)
		}
		if s.Title() != tc.title {
			t.Fatalf("title = %q, want %q", s.Title(), tc.title)
		}
	}
}
