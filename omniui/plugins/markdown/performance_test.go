package markdown

import (
	"strings"
	"testing"
)

func BenchmarkLongMarkdownStableView(b *testing.B) {
	source := strings.Repeat("## Section\n\nA **bold** paragraph with [link](https://example.com), `code`, and 中文文本.\n\n", 500)
	var s State
	s.View("md", source, Options{})
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if _, err := s.View("md", source, Options{}); err != nil {
			b.Fatal(err)
		}
	}
}
func BenchmarkMarkdownStreamingView(b *testing.B) {
	base := strings.Repeat("Paragraph with **bold** words and 中文.\n\n", 250)
	var s State
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		for i := 0; i < 8; i++ {
			if _, err := s.View("md", base+strings.Repeat(" text", i), Options{}); err != nil {
				b.Fatal(err)
			}
		}
	}
}

// FullParse uses the same parser/state/control builder while disabling only
// append reuse, providing a same-revision comparison under identical load.
func BenchmarkMarkdownStreamingFullParse(b *testing.B) {
	base := strings.Repeat("Paragraph with **bold** words and 中文.\n\n", 250)
	var s State
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		for i := 0; i < 8; i++ {
			s.doc = nil
			if _, err := s.View("md", base+strings.Repeat(" text", i), Options{}); err != nil {
				b.Fatal(err)
			}
		}
	}
}

func BenchmarkStreamingCode(b *testing.B) {
	base := strings.Repeat("## 中文\n\nParagraph with **bold**.\n\n~~~go\nfunc main() {}\n~~~\n\n", 100)
	var s State
	b.ReportAllocs()
	for b.Loop() {
		for i := range 8 {
			if _, err := s.View("doc", base+"~~~go\n"+strings.Repeat("x", i), Options{}); err != nil {
				b.Fatal(err)
			}
		}
	}
}
