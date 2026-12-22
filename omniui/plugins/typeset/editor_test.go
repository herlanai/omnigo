package typeset

import (
	"bytes"
	"math"
	"os"
	"testing"
	"unicode/utf8"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
)

func TestShapedEditorLine(t *testing.T) {
	s, err := New(goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	bold, err := New(gobold.TTF)
	if err != nil {
		t.Fatal(err)
	}
	plain := ui.TextFormat{}
	strong := ui.TextFormat{Bold: true}
	if _, err := s.ShapeEditorRun("ab", 14, false, strong); err == nil {
		t.Fatal("unknown variant")
	}
	s.SetEditorStyle(strong, bold)
	text := "Voila é."
	a, err := s.ShapeEditorRun(text, 14, false, plain)
	if err != nil || len(a.Advances) != utf8.RuneCountInString(text) || a.Baseline <= 0 || bytes.Equal(a.Mask.Pix, make([]byte, len(a.Mask.Pix))) {
		t.Fatal(err, a)
	}
	b, err := s.ShapeEditorRun(text, 14, false, strong)
	if err != nil || bytes.Equal(a.Mask.Pix, b.Mask.Pix) {
		t.Fatal(err)
	}
	if _, err := s.ShapeEditorRun(text, math.NaN(), false, plain); err == nil {
		t.Fatal("invalid scale accepted")
	}
	surface, err := ui.NewSurface(320, 220, ui.NewTheme(false))
	if err != nil {
		t.Fatal(err)
	}
	defer surface.Close()
	editor := ui.NewRichEditor(text)
	editor.Text.SetEditorShaper(s)
	editor.Text.Select(0, 3)
	editor.ToggleFormat("bold")
	if err := surface.Mount(ui.RichTextEditor("rich", editor, nil)); err != nil {
		t.Fatal(err)
	}
	if _, err := surface.Render(); err != nil {
		t.Fatal(err)
	}
}

func TestArabicEditorWithFont(t *testing.T) {
	path := os.Getenv("OMNIGO_TEST_EDITOR_FONT")
	if path == "" {
		t.Skip("set OMNIGO_TEST_EDITOR_FONT to a trusted Arabic/Hebrew TTF")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	shaper, err := New(raw)
	if err != nil {
		t.Fatal(err)
	}
	const text = "سلام"
	line, err := shaper.ShapeEditorRun(text, 18, true, ui.TextFormat{})
	if err != nil {
		t.Fatal(err)
	}
	var fullWidth, isolatedWidth float64
	for i, ch := range []rune(text) {
		single, err := shaper.ShapeEditorRun(string(ch), 18, true, ui.TextFormat{})
		if err != nil {
			t.Fatal(err)
		}
		fullWidth += line.Advances[i]
		isolatedWidth += single.Advances[0]
	}
	if fullWidth <= 0 || math.Abs(fullWidth-isolatedWidth) < .5 {
		t.Fatalf("contextual shaping absent %g vs %g", fullWidth, isolatedWidth)
	}
	surface, err := ui.NewSurface(360, 240, ui.NewTheme(false))
	if err != nil {
		t.Fatal(err)
	}
	defer surface.Close()
	b := ui.NewTextBuffer(text + "\nאבג 123\nhello")
	b.SetEditorShaper(shaper)
	b.Select(0, 0)
	st := &ui.CodeEditorState{Text: b}
	if err := surface.Mount(ui.CodeEditor("shaped", st, ui.CodeEditorOptions{FontSize: 18, SoftWrap: true, Height: 160})); err != nil {
		t.Fatal(err)
	}
	if !surface.Focus("shaped/input") {
		t.Fatal("focus")
	}
	a, _ := surface.NativeTextRect(0)
	z, _ := surface.NativeTextRect(4)
	if math.Abs(a.X-z.X-fullWidth) > .05 {
		t.Fatalf("geometry %g vs %g", a.X-z.X, fullWidth)
	}
	var width float64
	for i := 0; i < len(line.Advances); i++ {
		width += line.Advances[i]
		if err := surface.Key(ui.KeyEvent{Key: "Left"}); err != nil {
			t.Fatal(err)
		}
		_, c := b.Selection()
		pos, ok := surface.NativeTextRect(c)
		if !ok || c != i+1 || math.Abs(a.X-pos.X-width) > .05 {
			t.Fatal("visual nav", i, c, width, pos)
		}
		if got, ok := surface.NativeTextIndex(pos.X, pos.Y+4); !ok || got != c {
			t.Fatal("hit", got, c)
		}
	}
	if _, err := surface.Render(); err != nil {
		t.Fatal(err)
	}
	t.Logf("joined advance %.3f vs isolated %.3f", fullWidth, isolatedWidth)
}
