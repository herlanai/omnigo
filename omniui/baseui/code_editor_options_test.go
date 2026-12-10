package baseui

import (
	"bytes"
	"image/color"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestCodeEditorWrapGeometry(t *testing.T) {
	s, _ := NewSurface(240, 400, NewTheme(false))
	defer s.Close()
	source := strings.Repeat("中文abc ", 20) + "\nlast"
	st := &CodeEditorState{Text: NewTextBuffer(source)}
	mount(t, s, CodeEditor("code", st, CodeEditorOptions{Height: 320, FontSize: 20, LineHeight: 1.8, SoftWrap: true}))
	s.Focus("code/input")
	item, _ := s.enabled("code/input")
	metrics := s.textSurface(item.element)
	rows := codeRowsAt(item.element, source, item.bounds.W, metrics)
	if len(rows) < 3 {
		t.Fatal("source did not wrap")
	}
	for i, row := range rows {
		if row.Start == row.End {
			continue
		}
		location := utf16Length(source[:row.Start])
		r, ok := s.NativeTextRect(location)
		if !ok || r.H != 36 {
			t.Fatalf("line metrics %v %v", r, ok)
		}
		at, ok := s.NativeTextIndex(r.X, r.Y+10)
		if !ok || at != location {
			t.Fatalf("row %d hit=%d want=%d", i, at, location)
		}
		last := row.End
		_, n := utf8.DecodeLastRuneInString(source[row.Start:last])
		last -= n
		x := item.bounds.X + inputTextInset(item.element) + metrics.textWidth(source[row.Start:last]) + 0.1
		at, ok = s.NativeTextIndex(x, r.Y+10)
		if !ok || at != utf16Length(source[:last]) {
			t.Fatalf("wrapped last rune hit %d want %d", at, utf16Length(source[:last]))
		}
	}
	if st.Text.String() != source || st.Text.Undo() {
		t.Fatal("layout changed document")
	}
}
func TestPasswordHidesAccessibilityAndClipboard(t *testing.T) {
	s, _ := NewSurface(320, 100, NewTheme(false))
	defer s.Close()
	b := NewTextBuffer("a😀秘密")
	mount(t, s, Input("secret", "API key", b).Password(true))
	s.Focus("secret")
	b.Select(0, 4)
	for _, a := range s.Accessibility() {
		if a.ID == "secret" && a.Value != "••••" {
			t.Fatalf("exposed %q", a.Value)
		}
	}
	state, ok := s.AccessibleText("secret")
	if !ok || state.Text != "••••" || state.Selected.Length != 4 {
		t.Fatal(state)
	}
	if _, ok := s.CopySelection(); ok {
		t.Fatal("copied secret")
	}
	if _, ok, _ := s.CutSelection(); ok {
		t.Fatal("cut secret")
	}
	if b.String() != "a😀秘密" {
		t.Fatal("mutated secret")
	}
	r, _ := s.NativeTextRect(1)
	at, _ := s.NativeTextIndex(r.X, r.Y+2)
	if at != 1 {
		t.Fatal("masked geometry", at)
	}
}
func TestDiffReviewPreservesNavigation(t *testing.T) {
	s, _ := NewSurface(720, 480, NewTheme(false))
	defer s.Close()
	st := &DiffState{Old: "a\nx\nb\ny\nc", New: "a\nX\nb\nY\nc"}
	mount(t, s, DiffReview("diff", st, 240))
	click(t, s, "diff/next")
	if st.Current != 1 {
		t.Fatal("navigation disabled")
	}
	click(t, s, "diff/revert")
	if st.New != "a\nX\nb\nY\nc" {
		t.Fatal("review mutated")
	}
}

func TestCodeEditorReplaceAllAndFindPrevious(t *testing.T) {
	s, _ := NewSurface(600, 500, NewTheme(false))
	defer s.Close()
	state := &CodeEditorState{Text: NewTextBuffer("a 二 a 三 a"), Find: FindBarState{Open: true, Query: NewTextBuffer("a")}, Replace: NewTextBuffer("替换")}
	build := func() *Element { return CodeEditor("code", state, CodeEditorOptions{Height: 300}) }
	mount(t, s, build())
	click(t, s, "code/find/next")
	a, _ := state.Text.Selection()
	if a != 4 {
		t.Fatal("next", a)
	}
	mount(t, s, build())
	click(t, s, "code/find/previous")
	a, _ = state.Text.Selection()
	if a != 0 {
		t.Fatal("previous", a)
	}
	mount(t, s, build())
	click(t, s, "code/replace/all")
	if state.Text.String() != "替换 二 替换 三 替换" {
		t.Fatal(state.Text.String())
	}
	state.Text.Undo()
	if state.Text.String() != "a 二 a 三 a" {
		t.Fatal("replace undo")
	}
	bounds, _ := s.Bounds("code/input")
	viewport, _ := s.Bounds("code/scroll")
	if bounds.W < viewport.W-20 {
		t.Fatal("editor did not fill viewport", bounds, viewport)
	}
}

func TestCodeFoldingGutterKeyboardAndBrackets(t *testing.T) {
	s, _ := NewSurface(640, 400, NewTheme(false))
	defer s.Close()
	source := "func main() {\n    print(\"}\")\n}\nafter()"
	st := &CodeEditorState{Text: NewTextBuffer(source)}
	st.Text.Select(0, 0)
	build := func() *Element {
		return CodeEditor("code", st, CodeEditorOptions{Height: 300, Language: "go", FontSize: 14})
	}
	mount(t, s, build())
	s.Focus("code/input")
	open := strings.Index(source, "{")
	st.Text.Select(open, open)
	a, z := st.matchingBrackets()
	if a != open || z != strings.Index(source, "\n}")+1 {
		t.Fatal("bracket matching included string", a, z)
	}
	item, _ := s.enabled("code/input")
	x := item.bounds.X + inputTextInset(item.element) - 10
	y := item.bounds.Y + 15
	if err := s.Pointer(PointerEvent{Kind: "down", X: x, Y: y}); err != nil {
		t.Fatal(err)
	}
	if !st.Folded[0] {
		t.Fatal("gutter did not collapse")
	}
	mount(t, s, build())
	item, _ = s.enabled("code/input")
	rows := codeRowsAt(item.element, source, item.bounds.W, s.textSurface(item.element))
	if len(rows) != 2 || rows[1].Line != 3 {
		t.Fatal("hidden source rows", rows)
	}
	if st.Text.String() != source || st.Text.Undo() {
		t.Fatal("fold changed document")
	}
	s.Focus("code/input")
	s.Key(KeyEvent{Key: "]", Command: true, Alt: true})
	mount(t, s, build())
	if st.Folded[0] {
		t.Fatal("keyboard did not expand")
	}
	s.Key(KeyEvent{Key: "[", Command: true, Alt: true})
	mount(t, s, build())
	if !st.Folded[0] {
		t.Fatal("keyboard did not fold")
	}
	// A search/programmatic selection inside a folded range reveals it.
	st.Text.Select(17, 17)
	mount(t, s, build())
	if st.Folded[0] {
		t.Fatal("selection remained hidden")
	}
	if _, err := s.Render(); err != nil {
		t.Fatal(err)
	}
}
func TestCodeIndentFoldingAndReadOnlyNavigation(t *testing.T) {
	s, _ := NewSurface(300, 300, NewTheme(false))
	defer s.Close()
	st := &CodeEditorState{Text: NewTextBuffer("def run():\n    return 1\nafter()")}
	st.Text.Select(0, 0)
	mount(t, s, CodeEditor("code", st, CodeEditorOptions{Language: "python", Height: 220, ReadOnly: true}))
	s.Focus("code/input")
	if !st.ToggleFold(0) {
		t.Fatal("indentation block not foldable")
	}
	st.ToggleFold(0)
	s.Key(KeyEvent{Key: "Down"})
	_, caret := st.Text.Selection()
	if caret == 0 {
		t.Fatal("readonly navigation blocked")
	}
	before := st.Text.String()
	s.Key(KeyEvent{Key: "Enter"})
	if st.Text.String() != before {
		t.Fatal("readonly modified")
	}
}

func TestCodeAppearanceAndTabStopRendering(t *testing.T) {
	render := func(source string) ([]byte, *Surface, *CodeEditorState) {
		surface, _ := NewSurface(600, 240, NewTheme(false))
		state := &CodeEditorState{Text: NewTextBuffer(source)}
		state.Text.Select(0, 0)
		appearance := &CodeEditorAppearance{Background: color.NRGBA{255, 255, 255, 255}, Text: color.NRGBA{40, 40, 40, 255}, LineNumber: color.NRGBA{140, 140, 140, 255}, ActiveLineNumber: color.NRGBA{40, 40, 40, 255}, Cursor: color.NRGBA{40, 40, 40, 255}, GutterWidth: 62, IndentGuide: color.NRGBA{0, 0, 0, 0}}
		mount(t, surface, CodeEditor("code", state, CodeEditorOptions{Height: 220, FontSize: 13, LineHeight: 1.65, HideStatus: true, Appearance: appearance}))
		surface.Focus("code/input")
		surface.Key(KeyEvent{Key: "Left"})
		img, err := surface.Render()
		if err != nil {
			t.Fatal(err)
		}
		bounds, _ := surface.Bounds("code/input")
		for _, p := range [][2]int{{int(bounds.X), int(bounds.Y)}, {int(bounds.X + bounds.W - 2), int(bounds.Y + 100)}, {int(bounds.X + 300), int(bounds.Y + 100)}} {
			if img.RGBAAt(p[0], p[1]) != (color.RGBA{255, 255, 255, 255}) {
				t.Fatal("editor inherited form chrome", p, img.RGBAAt(p[0], p[1]))
			}
		}
		return img.Pix, surface, state
	}
	tabs, s, state := render("\tx\ty")
	defer s.Close()
	spaces, other, _ := render("    x   y")
	defer other.Close()
	if !bytes.Equal(tabs, spaces) {
		t.Fatal("tab painting differs from tab-stop spaces")
	}
	first, _ := s.NativeTextRect(0)
	afterFirst, _ := s.NativeTextRect(1)
	afterSecond, _ := s.NativeTextRect(3)
	item, _ := s.enabled("code/input")
	metrics := s.textSurface(item.element)
	if afterFirst.X-first.X != metrics.textWidth("    ") || afterSecond.X-first.X != metrics.textWidth("        ") {
		t.Fatal("tab stops drift", first, afterFirst, afterSecond)
	}
	index, ok := s.NativeTextIndex(afterSecond.X, afterSecond.Y+2)
	if !ok || index != 3 {
		t.Fatal("tab hit geometry", index)
	}
	if first.H != 21 || state.Text.String() != "\tx\ty" || state.Text.Undo() {
		t.Fatal("appearance changed document or line pitch")
	}
}
func TestGoSemanticTokenColors(t *testing.T) {
	runs, _ := scanCodeLine("func run(value string) { print(value); value += 2; _ = nil }", lexNormal, "go")
	want := map[int]bool{1: false, 4: false, 5: false, 6: false, 7: false, 8: false}
	for _, run := range runs {
		if _, ok := want[run.style]; ok {
			want[run.style] = true
		}
	}
	for style, found := range want {
		if !found {
			t.Fatalf("missing token class %d: %+v", style, runs)
		}
	}
}
