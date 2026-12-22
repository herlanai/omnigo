package baseui

import (
	"fmt"
	"strings"
	"testing"
)

func BenchmarkEditor100K(b *testing.B) {
	for _, wrap := range []bool{false, true} {
		name := "NoWrap"
		if wrap {
			name = "Wrap"
		}
		b.Run(name, func(b *testing.B) {
			st := &CodeEditorState{Text: NewTextBuffer(strings.Repeat("\tvalue := compute(123) // sample\n", 100000))}
			o := CodeEditorOptions{Height: 700, FontSize: 13, LineHeight: 1.65, Language: "go", SoftWrap: wrap, HideStatus: true}
			build := func() {
				root := CodeEditor("editor", st, o)
				var walk func(*Element)
				walk = func(e *Element) {
					if e.measureContent != nil {
						e.measureContent(1000)
					}
					for _, c := range e.children {
						walk(c)
					}
				}
				walk(root)
			}
			build()
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				build()
			}
		})
	}
}
func BenchmarkDiff100K(b *testing.B) {
	old := strings.Repeat("unchanged line\n", 100000)
	next := old[:len(old)/2] + "new line\n" + old[len(old)/2:]
	s := &DiffState{Old: old, New: next}
	DiffView("diff", s, 700, nil)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		DiffView("diff", s, 700, nil)
	}
}

func BenchmarkEditor100KEdit(b *testing.B) {
	st := &CodeEditorState{Text: NewTextBuffer(strings.Repeat("\tvalue := compute(123) // sample\n", 100000))}
	o := CodeEditorOptions{Height: 700, FontSize: 13, LineHeight: 1.65, Language: "go", HideStatus: true}
	build := func() {
		root := CodeEditor("editor", st, o)
		var walk func(*Element)
		walk = func(e *Element) {
			if e.measureContent != nil {
				e.measureContent(1000)
			}
			for _, c := range e.children {
				walk(c)
			}
		}
		walk(root)
	}
	build()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		st.Text.Select(10, 11)
		st.Text.Replace(string(rune('a' + i%2)))
		build()
	}
}
func BenchmarkDiff100KCold(b *testing.B) {
	old := strings.Repeat("unchanged line\n", 100000)
	next := old[:len(old)/2] + "new line\n" + old[len(old)/2:]
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s := &DiffState{Old: old, New: next}
		DiffView("diff", s, 700, nil)
	}
}

func BenchmarkEditorUnique100KCold(b *testing.B) {
	var text strings.Builder
	for i := 0; i < 100000; i++ {
		fmt.Fprintf(&text, "line %06d — editor benchmark: the quick brown fox jumps over the lazy dog\n", i)
	}
	source := text.String()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		st := &CodeEditorState{Text: NewTextBuffer(source)}
		root := CodeEditor("editor", st, CodeEditorOptions{Height: 700, FontSize: 13, FontFamily: "system-monospace", LineHeight: 1.65, Language: "text", HideStatus: true})
		var walk func(*Element)
		walk = func(e *Element) {
			if e.measureContent != nil {
				e.measureContent(1000)
			}
			for _, c := range e.children {
				walk(c)
			}
		}
		walk(root)
	}
}

func BenchmarkEditor100KHorizontalKeys(b *testing.B) {
	st := &CodeEditorState{Text: NewTextBuffer(strings.Repeat("\tvalue := compute(123) // sample\n", 100000))}
	at := st.Text.Snapshot().Summary().Runes/2 + 3
	st.Text.Select(at, at)
	o := CodeEditorOptions{Language: "go"}
	b.ReportAllocs()
	for b.Loop() {
		st.codeKey(KeyEvent{Key: "Left"}, o, nil, 800, 20, 600)
		st.codeKey(KeyEvent{Key: "Right"}, o, nil, 800, 20, 600)
	}
}

// Insert and backspace in the middle of the document. Include view creation
// and measurement, with no full-string callbacks or native text export.
func BenchmarkEditorTypingScale(b *testing.B) {
	for _, lines := range []int{10000, 100000, 1000000} {
		b.Run(fmt.Sprint(lines), func(b *testing.B) {
			st := &CodeEditorState{Text: NewTextBuffer(strings.Repeat("\tvalue := compute(123) // sample\n", lines))}
			o := CodeEditorOptions{Height: 700, FontSize: 13, LineHeight: 1.65, Language: "go", HideStatus: true}
			measure := func() {
				root := CodeEditor("editor", st, o)
				var walk func(*Element)
				walk = func(e *Element) {
					if e.measureContent != nil {
						e.measureContent(1000)
					}
					for _, c := range e.children {
						walk(c)
					}
				}
				walk(root)
			}
			at := st.Text.Snapshot().Summary().Runes/2 + 3
			st.Text.Select(at, at)
			measure()
			b.ReportAllocs()
			for b.Loop() {
				st.Text.Replace("x")
				measure()
				st.Text.key(KeyEvent{Key: "Backspace"}, true, false)
				measure()
			}
		})
	}
}
