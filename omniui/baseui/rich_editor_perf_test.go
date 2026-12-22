package baseui

import (
	"strings"
	"testing"
)

// Include the complete span export that also feeds a mounted preview.
func BenchmarkRichEditorFormatSelection(b *testing.B) {
	st := NewRichEditor(strings.Repeat("plain words 中文 👩‍💻 text\n", 10000))
	st.Text.Select(50000, 50016)
	b.ReportAllocs()
	for b.Loop() {
		st.ToggleFormat("bold")
		if len(st.Spans()) == 0 {
			b.Fatal("no spans")
		}
	}
}
