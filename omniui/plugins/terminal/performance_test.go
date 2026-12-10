package terminal

import (
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"strings"
	"testing"
)

func BenchmarkTerminalHistoryView(b *testing.B) {
	s, _ := NewScreen(20, 24)
	s.HistoryLimit = 10000
	s.Feed([]byte(strings.Repeat("line of output\r\n", 10024)))
	scroll := &ui.ScrollState{}
	selection := &SelectionState{}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		View("term", s, ViewOptions{ScrollState: scroll, Selection: selection})
	}
}
func BenchmarkTerminalOutput(b *testing.B) {
	s, _ := NewScreen(80, 24)
	data := []byte("\x1b[32moutput message\x1b[0m\r\n")
	b.ReportAllocs()
	for b.Loop() {
		s.Feed(data)
	}
}
