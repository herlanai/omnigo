package baseui

import (
	"strings"
	"testing"
)

func BenchmarkLongCursor(b *testing.B) {
	v := NewTextBuffer(strings.Repeat("hello 中文👩‍💻.\n", 100000))
	b.ReportAllocs()
	for b.Loop() {
		v.key(KeyEvent{Key: "Left"}, true, false)
		v.key(KeyEvent{Key: "Right"}, true, false)
	}
}
func BenchmarkWrapMixed(b *testing.B) {
	s, _ := NewSurface(500, 300, NewTheme(false))
	defer s.Close()
	e := Text("t", strings.Repeat("hello e\u0301 emoji 👩‍💻 xyz 中文\t ", 90)).Wrap(true)
	b.ReportAllocs()
	for b.Loop() {
		s.textLines(e, 260)
	}
}

func TestGraphemeEditing(t *testing.T) {
	for _, c := range []string{"e\u0301", "👍🏽", "🇨🇳", "👩‍💻", "👨‍👩‍👧‍👦", "\r\n", "字", "한"} {
		b := NewTextBuffer("a\n" + c + "b")
		end := 2 + len([]rune(c))
		b.Select(2, 2)
		b.key(KeyEvent{Key: "Right", Shift: true}, true, false)
		if b.Selected() != c {
			t.Errorf("selection %q => %q", c, b.Selected())
		}
		b.Select(end, end)
		b.key(KeyEvent{Key: "Left"}, true, false)
		if b.caret != 2 {
			t.Errorf("%q caret %d", c, b.caret)
		}
		b.key(KeyEvent{Key: "Delete"}, true, true)
		if b.String() != "a\n"+c+"b" {
			t.Fatal("read only")
		}
		b.key(KeyEvent{Key: "Delete"}, true, false)
		if b.String() != "a\nb" || !b.Undo() {
			t.Fatal("delete", c)
		}
		b.Select(end, end)
		b.key(KeyEvent{Key: "Backspace"}, true, false)
		if b.String() != "a\nb" {
			t.Fatal("backspace", c)
		}
		if !b.Undo() {
			t.Fatal("undo")
		}
		b.SetComposition("正在输入")
		b.key(KeyEvent{Key: "Backspace"}, true, false)
		if b.String() != "a\n"+c+"b" || b.Composition() == "" {
			t.Fatal("marked text")
		}
	}
}

func TestWrapKeepsWholeGraphemes(t *testing.T) {
	s, _ := NewSurface(300, 300, NewTheme(false))
	defer s.Close()
	const cluster = "👩‍💻"
	got := s.textLines(Text("label", cluster+"e\u0301").Wrap(true), 1)
	if len(got) != 2 || got[0] != cluster || got[1] != "e\u0301" {
		t.Fatal(got)
	}
	if got := fitLabel(cluster+"abcdef", 4, func(s string) float64 { return float64(len([]rune(s))) }); got != "..." {
		t.Fatal(got)
	}
	for i := 1; i <= 33; i++ {
		line := clusterLine{text: strings.Repeat("x", 33)}
		if got := line.fit(0, float64(i), func(s string) float64 { return float64(len(s)) }); got != i {
			t.Fatal(i, got)
		}
	}
}

func TestNativeHitAndPartialDeletion(t *testing.T) {
	s := surface(t)
	const family = "👨‍👩‍👧‍👦"
	b := NewTextBuffer("A" + family + "éB")
	mount(t, s, Input("field", "Text", b))
	if !s.Focus("field") {
		t.Fatal("focus")
	}
	for x := 0.; x < 240; x += 0.5 {
		at, ok := s.NativeTextIndex(x, 18)
		if !ok || (at != 0 && at != 1 && at != 12 && at != 14 && at != 15) {
			t.Fatalf("hit inside cluster: %d at %v", at, x)
		}
	}
	for _, key := range []string{"Delete", "Backspace"} {
		b.Select(3, 3)
		b.key(KeyEvent{Key: key}, false, false)
		if b.String() != "AéB" || !b.Undo() {
			t.Fatal(key, b.String())
		}
	}
}
