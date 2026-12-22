package baseui

import (
	"bytes"
	"image"
	"slices"
	"strings"
	"testing"
)

func TestEditorVisualStopsNativeAndPointer(t *testing.T) {
	for _, kind := range []string{"input", "textarea", "code", "wrapped", "rich"} {
		t.Run(kind, func(t *testing.T) {
			s, err := NewSurface(580, 240, NewTheme(false))
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			b := NewTextBuffer("אבג")
			var e *Element
			const id = "doc/input"
			switch kind {
			case "input":
				e = Input(id, "rtl", b)
			case "textarea":
				e = Textarea(id, "rtl", b)
			case "rich":
				st := NewRichEditor(b.String())
				b = st.Text
				e = RichTextEditor("doc", st, nil)
			default:
				e = CodeEditor("doc", &CodeEditorState{Text: b}, CodeEditorOptions{SoftWrap: kind == "wrapped", Height: 180})
			}
			mount(t, s, e)
			if !s.Focus(id) {
				t.Fatal("no focus")
			}
			b.Select(0, 0)
			rects := [4]Rect{}
			for i := range rects {
				r, ok := s.NativeTextRect(i)
				if !ok || i > 0 && r.X >= rects[i-1].X {
					t.Fatalf("RTL caret %d: %+v previous %+v", i, r, rects)
				}
				rects[i] = r
				got, ok := s.NativeTextIndex(r.X, r.Y+r.H/2)
				if !ok || got != i {
					t.Fatalf("hit at %d returned %d", i, got)
				}
			}
			for _, k := range []string{"Left", "Left", "Right"} {
				if err := s.Key(KeyEvent{Key: k}); err != nil {
					t.Fatal(err)
				}
			}
			if a, c := b.Selection(); a != 1 || c != 1 {
				t.Fatalf("after motion %d %d", a, c)
			}
			if err := s.Key(KeyEvent{Key: "Left", Shift: true}); err != nil || b.Selected() != "ב" {
				t.Fatalf("shift %q %v", b.Selected(), err)
			}
			r := rects[1]
			for _, kind := range []string{"down", "up"} {
				if err := s.Pointer(PointerEvent{Kind: kind, X: r.X - 1, Y: r.Y + r.H/2}); err != nil {
					t.Fatal(err)
				}
			}
			if a, c := b.Selection(); a != 1 || c != 1 {
				t.Fatalf("pointer %d %d", a, c)
			}
			if err := s.EditNativeText("ד😀", TextRange{-1, 0}, &TextRange{1, 0}); err != nil {
				t.Fatal(err)
			}
			if _, ok := s.NativeTextRect(3); ok {
				t.Fatal("accepted split surrogate")
			}
			if _, ok := s.NativeTextRect(2); !ok {
				t.Fatal("missing marked rect")
			}
			if _, err := s.Render(); err != nil {
				t.Fatal(err)
			}
			if err := s.Key(KeyEvent{Key: "Left"}); err != nil || b.caret != 1 {
				t.Fatal("preedit moved committed caret")
			}
			if err := s.EditNativeText("ד", TextRange{-1, 0}, nil); err != nil || b.String() != "אדבג" {
				t.Fatal(err, b.String())
			}
			if err := s.Key(KeyEvent{Key: "Z", Command: true}); err != nil || b.String() != "אבג" {
				t.Fatal("undo", err, b.String())
			}
		})
	}
}

func TestEditorMixedDirectionAffinityAndSelection(t *testing.T) {
	s, st, _ := editorHarness(t, "ab אבג cd\r\nאבג 12", CodeEditorOptions{Language: "go", Diagnostics: []CodeDiagnostic{{Start: 1, End: 5}}})
	e := s.entries[s.index["code/input"]].element
	v := s.textSurface(e).editorView(e, st.Text.document, 400)
	row, ok := v.row(0, false)
	if !ok {
		t.Fatal("missing visual layout")
	}
	var display strings.Builder
	for _, cell := range row.line.cells {
		display.WriteString(cell.text)
	}
	if display.String() != "ab גבא cd" {
		t.Fatal(display.String())
	}
	var areas [][2]float64
	row.line.spans(1, 5, func(left, width float64) { areas = append(areas, [2]float64{left, width}) })
	if len(areas) != 2 || areas[0][0]+areas[0][1] >= areas[1][0] {
		t.Fatal(areas)
	}
	st.Text.Select(2, 2)
	prev, _ := s.NativeTextRect(2)
	var positions []int
	for range 5 {
		if err := s.Key(KeyEvent{Key: "Right"}); err != nil {
			t.Fatal(err)
		}
		_, pos := st.Text.Selection()
		positions = append(positions, pos)
		rect, ok := s.NativeTextRect(pos)
		if !ok || rect.X <= prev.X {
			t.Fatalf("visual progress %+v to %+v, positions=%v", prev, rect, positions)
		}
		prev = rect
	}
	if !slices.Equal(positions, []int{3, 5, 4, 3, 7}) {
		t.Fatal(positions)
	}
	s.Key(KeyEvent{Key: "Down"})
	if st.Text.caret < 11 {
		t.Fatal(st.Text.caret)
	}
	s.Key(KeyEvent{Key: "Up"})
	if st.Text.caret != 7 {
		t.Fatal(st.Text.caret)
	}
	st.Text.Select(1, 5)
	if _, err := s.Render(); err != nil {
		t.Fatal(err)
	}
	if got, ok := s.CopySelection(); !ok || got != "b אב" {
		t.Fatal(got)
	}
}

func TestEditorBidiMarkIsIndivisible(t *testing.T) {
	s, st, _ := editorHarness(t, "א\u05b8ב👩‍💻", CodeEditorOptions{ReadOnly: true})
	for _, key := range []string{"Left", "Left", "Left", "Right", "Right", "Right"} {
		if err := s.Key(KeyEvent{Key: key}); err != nil {
			t.Fatal(err)
		}
		if st.Text.snapGrapheme(st.Text.caret) != st.Text.caret {
			t.Fatal(st.Text.caret)
		}
	}
	s.Key(KeyEvent{Key: "Backspace"})
	s.TextInput("q")
	if st.Text.String() != "א\u05b8ב👩‍💻" {
		t.Fatal(st.Text.String())
	}
}

func TestRichEditorInlineStylesCompositionAndScroll(t *testing.T) {
	for _, dark := range []bool{false, true} {
		s, err := NewSurface(580, 260, NewTheme(dark))
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		st := NewRichEditor("Wide text אבג")
		b := st.Text
		build := func() { mount(t, s, RichTextEditor("doc", st, nil)) }
		build()
		if _, ok := s.index["doc/preview"]; ok {
			t.Fatal("separate preview")
		}
		s.Focus("doc/input")
		b.Select(0, 4)
		before, err := s.Render()
		if err != nil {
			t.Fatal(err)
		}
		snapshot := bytes.Clone(before.Pix)
		old, _ := s.NativeTextRect(4)
		s.Key(KeyEvent{Command: true, Key: "B"})
		st.ToggleFormat("strike")
		const url = "https://example.org/path"
		if err := st.SetLink(url); err != nil {
			t.Fatal(err)
		}
		build()
		rect, _ := s.NativeTextRect(4)
		if rect.X == old.X {
			t.Fatal("bold geometry did not update")
		}
		img, err := s.Render()
		if err != nil {
			t.Fatal(err)
		}
		x, y := int(rect.X), int(rect.Y)
		changed := false
		for row := y; row < y+int(rect.H); row++ {
			start, end := img.PixOffset(0, row), img.PixOffset(x, row)
			if !bytes.Equal(snapshot[start:end], img.Pix[start:end]) {
				changed = true
				break
			}
		}
		if !changed {
			t.Fatal("inline paint did not change")
		}
		var link string
		st.OnLink = func(u string) { link = u }
		s.Pointer(PointerEvent{Kind: "down", X: rect.X - 1, Y: rect.Y + 6, Command: true})
		if link != url {
			t.Fatal(link)
		}
		b.Select(4, 4)
		if !st.SetTypingFormat(TextFormat{Italic: true}) {
			t.Fatal("typing marks")
		}
		if err := s.EditNativeText("需", TextRange{-1, 0}, &TextRange{1, 0}); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Render(); err != nil {
			t.Fatal(err)
		}
		if err := s.EditNativeText("好", TextRange{-1, 0}, nil); err != nil {
			t.Fatal(err)
		}
		b.Select(4, 5)
		if got := st.SelectionSpans(); len(got) != 1 || !got[0].Italic || got[0].Bold {
			t.Fatal(got)
		}
		if !st.Undo() || b.String() != "Wide text אבג" || !st.Redo() || b.String() != "Wide好 text אבג" {
			t.Fatal(b.String())
		}
		b.Select(0, 0)
		b.Replace(strings.Repeat("abc 😀 אבג ", 160))
		build()
		if st.Scroll.Y <= 0 || len(st.layout.rows) < 10 {
			t.Fatal("no wrap", len(st.layout.rows), st.Scroll.Y)
		}
		target := image.NewRGBA(image.Rect(0, 0, 1160, 520))
		if err := s.RenderScaledInto(target, 2, nil); err != nil {
			t.Fatal(err)
		}
		for _, row := range st.layout.rows {
			if b.snapGrapheme(row.start) != row.start {
				t.Fatal(row.start)
			}
		}
	}
}

func TestEditorVisualMultipleCaretsCrossRuns(t *testing.T) {
	s, st, _ := editorHarness(t, "ab אבג cd\nab אבג cd", CodeEditorOptions{})
	if !st.SetSelections(CodeSelection{2, 2}, CodeSelection{12, 12}) {
		t.Fatal("selection")
	}
	for _, at := range []int{3, 5, 4, 3, 7} {
		if err := s.Key(KeyEvent{Key: "Right"}); err != nil {
			t.Fatal(err)
		}
		if got := st.Selections(); !slices.Equal(got, []CodeSelection{{at, at}, {at + 10, at + 10}}) {
			t.Fatal(got, at)
		}
	}
}

func TestRichEditorWrapAffinity(t *testing.T) {
	s, err := NewSurface(510, 230, NewTheme(false))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	st := NewRichEditor(strings.Repeat("abcdefghij", 12))
	st.Text.Select(0, 0)
	mount(t, s, RichTextEditor("r", st, nil))
	s.Focus("r/input")
	if len(st.layout.rows) < 2 {
		t.Fatal("missing wrap")
	}
	end := st.layout.rows[1].start
	prev, _ := s.NativeTextRect(end - 1)
	st.Text.Select(end-1, end-1)
	s.Key(KeyEvent{Key: "Right"})
	rowEnd, _ := s.NativeTextRect(st.Text.caret)
	if st.Text.caret != end || prev.Y != rowEnd.Y || rowEnd.X <= prev.X {
		t.Fatal(st.Text.caret, end, prev, rowEnd)
	}
	s.Key(KeyEvent{Key: "Right"})
	rowStart, _ := s.NativeTextRect(st.Text.caret)
	if rowStart.Y <= rowEnd.Y || rowStart.X >= rowEnd.X {
		t.Fatal(rowStart, rowEnd)
	}
	s.Key(KeyEvent{Key: "Left"})
	s.Key(KeyEvent{Key: "Left"})
	if st.Text.caret != end-1 {
		t.Fatal(st.Text.caret, end)
	}
}

func TestEditorWrappedOverride(t *testing.T) {
	// The second row contains only ASCII but starts inside the paragraph's
	// override. Its glyphs, hit tests and keyboard motion must all remain RTL.
	text := "a\u202e" + strings.Repeat("abcd", 50) + "\u202c"
	for _, kind := range []string{"code", "rich"} {
		t.Run(kind, func(t *testing.T) {
			s, err := NewSurface(320, 230, NewTheme(false))
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			b := NewTextBuffer(text)
			var e *Element
			if kind == "code" {
				e = CodeEditor("doc", &CodeEditorState{Text: b}, CodeEditorOptions{SoftWrap: true, Height: 190})
			} else {
				rich := NewRichEditor(text)
				b = rich.Text
				e = RichTextEditor("doc", rich, nil)
			}
			b.Select(0, 0)
			mount(t, s, e)
			if !s.Focus("doc/input") {
				t.Fatal("focus")
			}
			if _, err = s.Render(); err != nil {
				t.Fatal(err)
			}
			first, ok := s.NativeTextRect(3)
			if !ok {
				t.Fatal("missing first line")
			}
			i := 4
			for ; i < 150; i++ {
				next, ok := s.NativeTextRect(i)
				if ok && next.Y > first.Y {
					break
				}
			}
			i += 2
			prev, ok := s.NativeTextRect(i)
			next, okNext := s.NativeTextRect(i + 1)
			if i >= 150 || !ok || !okNext || prev.Y != next.Y || prev.X <= next.X {
				t.Fatal("wrapped RTL geometry", i, prev, next)
			}
			if at, ok := s.NativeTextIndex(next.X, next.Y+next.H/2); !ok || at != i+1 {
				t.Fatal("hit", at, i+1)
			}
			b.Select(i, i)
			if err := s.Key(KeyEvent{Key: "Left"}); err != nil || b.caret != i+1 {
				t.Fatal("motion", err, b.caret, i+1)
			}
			if err := s.Key(KeyEvent{Key: "Right"}); err != nil || b.caret != i {
				t.Fatal("motion", err, b.caret, i)
			}
			if b.String() != text {
				t.Fatal("soft wrap changed document")
			}
		})
	}
}
