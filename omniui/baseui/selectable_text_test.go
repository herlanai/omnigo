package baseui

import (
	"strings"
	"testing"
	"unicode/utf16"
)

func TestSelectableTextDocumentGeometryAndReadOnly(t *testing.T) {
	for _, dark := range []bool{false, true} {
		s, err := NewSurface(300, 200, NewTheme(dark))
		if err != nil {
			t.Fatal(err)
		}
		b := NewTextBuffer("文档标题")
		build := func() *Element {
			return Column("root", SelectableText("title", "document", b).FontSize(26).Width(240), Button("next", "next", nil)).Gap(8)
		}
		if err = s.Mount(build()); err != nil {
			t.Fatal(err)
		}
		title, _ := s.Bounds("title")
		next, _ := s.Bounds("next")
		if title.H >= 60 || next.Y != title.H+8 {
			t.Fatalf("textarea geometry leaked: title=%+v next=%+v", title, next)
		}
		s.Focus("title")
		b.Select(0, 2)
		if got, ok := s.CopySelection(); !ok || got != "文档" {
			t.Fatalf("copy=%q %v", got, ok)
		}
		s.TextInput("changed")
		s.Key(KeyEvent{Key: "Backspace"})
		if b.String() != "文档标题" {
			t.Fatal("document was editable")
		}
		s.Mount(build())
		if got, _ := s.CopySelection(); got != "文档" {
			t.Fatal("selection lost on remount")
		}
		img, err := s.Render()
		if err != nil {
			t.Fatal(err)
		}
		if got := img.RGBAAt(230, int(title.H/2)); got.R != s.theme.Background.R || got.G != s.theme.Background.G {
			t.Fatal("input background leaked")
		}
		s.Close()
	}
}
func TestSelectableTextWrappedDragUsesSourceOffsets(t *testing.T) {
	s, _ := NewSurface(160, 180, NewTheme(false))
	defer s.Close()
	source := strings.Repeat("word 中文 ", 8)
	b := NewTextBuffer(source)
	s.Mount(SelectableText("doc", "document", b).Width(130))
	item := s.entries[s.index["doc"]]
	metrics := s.textSurface(item.element)
	rows := metrics.selectableRows(item.element, 130)
	if len(rows) < 3 {
		t.Fatal("not wrapped")
	}
	s.Pointer(PointerEvent{Kind: "down", X: 0, Y: 1})
	s.Pointer(PointerEvent{Kind: "move", X: 0, Y: metrics.lineHeight()*2 + 1})
	s.Pointer(PointerEvent{Kind: "up", X: 0, Y: metrics.lineHeight()*2 + 1})
	location := len(utf16.Encode([]rune(source[:rows[2].Start])))
	rect, ok := s.NativeTextRect(location)
	if !ok || rect.Y != metrics.lineHeight()*2 {
		t.Fatalf("wrapped native text rect: %+v", rect)
	}
	index, ok := s.NativeTextIndex(rect.X, rect.Y+1)
	if !ok || index != location {
		t.Fatalf("native text hit=%d want=%d", index, location)
	}
	if got, ok := s.CopySelection(); !ok || got != source[:rows[2].Start] {
		t.Fatalf("wrapped copy %q want %q", got, source[:rows[2].Start])
	}
}
