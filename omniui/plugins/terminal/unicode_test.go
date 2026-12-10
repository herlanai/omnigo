package terminal

import (
	"reflect"
	"strings"
	"testing"
)

func TestWideAndCombiningAcrossPTYChunks(t *testing.T) {
	input := []byte("中文e\u0301👩\u200d💻🇨🇳!")
	a, _ := NewScreen(20, 2)
	b, _ := NewScreen(20, 2)
	a.Feed(input)
	for _, v := range input {
		b.Feed([]byte{v})
	}
	if !reflect.DeepEqual(a.Cells(), b.Cells()) {
		t.Fatal("UTF-8 chunking changed clusters")
	}
	x, _, _ := a.Cursor()
	if x != 10 {
		t.Fatalf("cursor column %d, want 10", x)
	}
	c := a.Cells()
	if c[0].Width != 2 || !c[1].Continuation || c[4].Text() != "e\u0301" || c[5].Text() != "👩\u200d💻" || c[7].Text() != "🇨🇳" {
		t.Fatalf("bad clusters: %+v", c[:10])
	}
	if !strings.HasPrefix(a.Text(), string(input)) {
		t.Fatal(a.Text())
	}
}
func TestWideWrappingOverwriteEraseAndResize(t *testing.T) {
	s, _ := NewScreen(4, 3)
	s.Feed([]byte("abc中"))
	x, y, _ := s.Cursor()
	if x != 2 || y != 1 {
		t.Fatalf("wide character did not wrap: %d,%d", x, y)
	}
	s.Feed([]byte("\x1b[2;2HX"))
	c := s.Cells()
	if c[4].Rune != ' ' || c[5].Rune != 'X' || c[5].Continuation {
		t.Fatal("overwriting continuation left half glyph")
	}
	s.Feed([]byte("\x1b[3;3H文\x1b[3;4H\x1b[K"))
	c = s.Cells()
	if c[10].Rune != ' ' || c[11].Continuation {
		t.Fatal("erase left half glyph")
	}
	s.Feed([]byte("\x1b[1;3H中"))
	s.Resize(3, 3)
	if s.Cells()[2].Rune != ' ' || s.Cells()[2].Width == 2 {
		t.Fatal("resize left clipped wide glyph")
	}
}
