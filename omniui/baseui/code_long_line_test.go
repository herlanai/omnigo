package baseui

import (
	"strings"
	"testing"

	"golang.org/x/image/font"
)

func TestCodeRunAdvanceMatchesWholePrefix(t *testing.T) {
	face := codeEditorFace(CodeEditorOptions{}, 13)
	a := codeAdvance{face: face}
	prefix := ""
	for _, run := range []string{"foo", "(", "中文", "\t", "AV", "\t123", ")"} {
		for _, r := range run {
			a.add(r)
		}
		prefix += run
		want := font.MeasureString(face, codeExpanded(prefix, 0))
		if a.width != want {
			t.Fatalf("prefix %q width %v, want %v", prefix, a.width, want)
		}
	}
}

func TestMinifiedCodePaintPreservesText(t *testing.T) {
	text := "[" + strings.Repeat("123,", 25000) + "0]"
	s, st, _ := editorHarness(t, text, CodeEditorOptions{Language: "json"})
	if _, err := s.Render(); err != nil {
		t.Fatal(err)
	}
	if st.Text.String() != text {
		t.Fatal("paint changed the source")
	}
}
