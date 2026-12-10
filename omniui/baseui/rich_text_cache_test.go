package baseui

import (
	"bytes"
	"strings"
	"testing"
)

func TestRichTextCacheMatchesFreshLayout(t *testing.T) {
	state := &RichTextState{}
	for i := 0; i < 16; i++ {
		spans := []TextSpan{{Text: "hello 中文 "}, {Text: "bold words with a link", Bold: i%2 == 0, Link: "https://example.com"}, {Text: " code ", Code: i%3 == 0, Italic: i%4 == 0, Strike: i%2 == 1}}
		o := RichTextOptions{State: state, Size: float64(12 + i%3*3), LineHeight: 1.2 + float64(i%2)*.3, Align: TextAlignment(i % 3), NoWrap: i%5 == 0, PreserveWhitespace: i%2 == 0}
		theme := NewTheme(i%2 == 1)
		width := 180 + i%4*20
		cached, _ := NewSurface(width, 180, theme)
		fresh, _ := NewSurface(width, 180, theme)
		if err := cached.Mount(RichText("text", spans, o)); err != nil {
			t.Fatal(err)
		}
		// Rebuild with the same retained state to exercise a hit.
		cached.Mount(RichText("text", spans, o))
		o.State = &RichTextState{}
		fresh.Mount(RichText("text", spans, o))
		a, err := cached.RenderScaled(1.5, nil)
		if err != nil {
			t.Fatal(err)
		}
		b, err := fresh.RenderScaled(1.5, nil)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(a.Pix, b.Pix) {
			t.Fatalf("cached layout differs case %d", i)
		}
		cached.Close()
		fresh.Close()
	}
}
func TestRichTextCacheDoesNotRetainLinkHandler(t *testing.T) {
	state := &RichTextState{}
	spans := []TextSpan{{Text: "link", Link: "target"}}
	old, newCalls := 0, 0
	oldElement := RichText("text", spans, RichTextOptions{State: state, OnLink: func(string) { old++ }})
	oldElement.measureContent(180)
	next := RichText("text", spans, RichTextOptions{State: state, OnLink: func(string) { newCalls++ }})
	next.measureContent(180)
	next.onKey(KeyEvent{Key: "Enter"})
	if old != 0 || newCalls != 1 {
		t.Fatal("stale link callback")
	}
	RichText("large", []TextSpan{{Text: strings.Repeat("x", 65537)}}, RichTextOptions{State: state})
	if state.layoutCache != nil {
		t.Fatal("oversized text retained")
	}
}
