package baseui

import (
	"maps"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

// Compare incremental checkpoints with a new editor on every operation.
// In particular a byte offset can change while the partner remains on another
// line, and a comment delimiter can change the interpretation of later lines.
func TestEditorStructureAfterEdits(t *testing.T) {
	for _, lang := range []string{"go", "javascript", "python", "text"} {
		t.Run(lang, func(t *testing.T) {
			st := &CodeEditorState{Text: NewTextBuffer("func f() {\n\t(foo(1), [2]); // 😀\n\t{}\n}\n"), Folded: map[int]bool{}}
			check := func(i int) {
				t.Helper()
				fresh := &CodeEditorState{Text: NewTextBuffer(st.Text.String()), Folded: maps.Clone(st.Folded)}
				fresh.prepare(lang)
				fresh.structure()
				st.prepare(lang)
				st.structure()
				if !slices.Equal(fresh.bracketPairs, st.bracketPairs) || !maps.Equal(fresh.foldRanges, st.foldRanges) || !maps.Equal(fresh.Folded, st.Folded) {
					t.Fatalf("step %d source %q: got pairs %v folds %v want %v %v", i, st.Text.String(), st.bracketPairs, st.foldRanges, fresh.bracketPairs, fresh.foldRanges)
				}
			}
			check(-1)
			st.ToggleFold(0)
			rng := rand.New(rand.NewPCG(3278, 54))
			inserts := []string{"", "x", "é", "长", "\t", "\n", "\r\n", "()", "{", "[", "]", "}", ")", "//", "/*", "*/", "`", "\"", "([", "😀"}
			for step := 0; step < 600; step++ {
				n := st.Text.Snapshot().Summary().Runes
				at := rng.IntN(n + 1)
				switch step % 31 {
				case 26:
					st.Text.Undo()
				case 27:
					st.Text.Redo()
				case 28:
					st.Text = NewTextBuffer(st.Text.String())
				default:
					st.Text.ReplaceRange(at, min(n, at+rng.IntN(3)), inserts[rng.IntN(len(inserts))])
				}
				check(step)
			}
		})
	}
}

func TestEditorStructurePropagatesLexicalEdits(t *testing.T) {
	s := &CodeEditorState{Text: NewTextBuffer("func f() {\n\t\n" + strings.Repeat("value(a)\n", 400) + "*/\n}\n")}
	s.prepare("go")
	s.structure()
	if s.foldRanges[0] != 403 {
		t.Fatal(s.foldRanges)
	}
	s.Text.ReplaceRange(12, 12, "/*")
	s.structure()
	if len(s.bracketPairs) != 4 {
		t.Fatal("comment should hide all call brackets", len(s.bracketPairs))
	}
	s.Text.Undo()
	s.structure()
	if len(s.bracketPairs) != 804 {
		t.Fatal("undo should restore brackets", len(s.bracketPairs))
	}
}

// Search controls are mounted only while the bar is open. Locate the editor
// by its stable ID rather than its sibling index in the current toolbar.
func testEditorInput(t *testing.T, root *Element) *Element {
	t.Helper()
	for _, child := range root.children {
		if child.id == root.id+"/scroll" && len(child.children) == 1 && child.children[0].id == root.id+"/input" {
			return child.children[0]
		}
	}
	t.Fatal("missing editor input")
	return nil
}

func TestEditorVisualAndWidthDifferential(t *testing.T) {
	for _, language := range []string{"go", "text"} {
		for _, wrap := range []bool{false, true} {
			options := CodeEditorOptions{Height: 120, FontSize: 13, Language: language, SoftWrap: wrap}
			s := &CodeEditorState{Text: NewTextBuffer("duplicate\nhello(1)\nduplicate\n👨‍👩‍👧‍👦\n")}
			rng := rand.New(rand.NewPCG(449, 991))
			replacements := []string{"", "A", "😀", "\n", "\r\n", "\t", "中文", "e\u0301", "👨‍👩‍👧‍👦", "/*", "*/", "(abc)", "duplicate", "long long long line"}
			check := func(st *CodeEditorState) {
				root := CodeEditor("editor", st, options)
				input := testEditorInput(t, root)
				input.measureContent(92)
				if !options.SoftWrap {
					source, _ := codeVirtualDocument(st.Text)
					st.visualRows(source, 1e20, options, nil)
				}
			}
			check(s)
			for i := 0; i < 120; i++ {
				s.Text.CancelComposition()
				length := s.Text.Snapshot().Summary().Runes
				at := rng.IntN(length + 1)
				switch i % 19 {
				case 8, 9:
					s.Text.Select(at, at)
					s.Text.SetComposition("中文")
				case 10:
					s.Text.Undo()
				case 11:
					s.Text.Redo()
				case 12:
					s.Text = NewTextBuffer(s.Text.String())
				case 13:
					options.FontSize = 12 + float64(rng.IntN(3))
				default:
					s.Text.ReplaceRange(at, min(length, at+rng.IntN(3)), replacements[rng.IntN(len(replacements))])
				}
				check(s)
				fresh := &CodeEditorState{Text: NewTextBuffer(s.Text.String())}
				fresh.Text.Select(s.Text.Selection())
				fresh.Text.SetComposition(s.Text.Composition())
				check(fresh)
				if !slices.Equal(s.visualCache.rows, fresh.visualCache.rows) || !maps.Equal(s.measuredLines, fresh.measuredLines) || s.measuredWidth != fresh.measuredWidth {
					t.Fatalf("%s wrap=%t step=%d source=%q width %.1f want %.1f got %v want %v", language, wrap, i, s.Text.String(), s.measuredWidth, fresh.measuredWidth, s.measuredLines, fresh.measuredLines)
				}
				for j, row := range fresh.cache.rows {
					if !slices.Equal(s.cache.row(j), row) {
						t.Fatalf("stale syntax on line %d", j)
					}
				}
			}
		}
	}
}

func TestEditorGraphemeNavigationAndWrap(t *testing.T) {
	face := codeEditorFace(CodeEditorOptions{}, 14)
	defer face.Close()
	for _, cluster := range []string{"e\u0301", "👍🏽", "👨‍👩‍👧‍👦", "🇨🇳", "\r\n"} {
		s, st, build := editorHarness(t, "a"+cluster+"b", CodeEditorOptions{})
		n := len([]rune(cluster))
		st.Text.Select(1, 1)
		s.Key(KeyEvent{Key: "Right"})
		if _, at := st.Text.Selection(); at != 1+n {
			t.Fatalf("split %q at %d", cluster, at)
		}
		s.Key(KeyEvent{Key: "Left"})
		if _, at := st.Text.Selection(); at != 1 {
			t.Fatalf("split %q at %d", cluster, at)
		}
		s.Key(KeyEvent{Key: "Delete"})
		if st.Text.String() != "ab" {
			t.Fatalf("delete split %q", cluster)
		}
		st.Text.Undo()
		st.Text.Select(1+n, 1+n)
		build()
		s.Key(KeyEvent{Key: "Backspace"})
		if st.Text.String() != "ab" {
			t.Fatalf("backspace split %q", cluster)
		}
		if cluster != "\r\n" {
			rows := codeVisualLines("a"+cluster+"b", 1, face)
			if len(rows) != 3 || rows[1].Start != 1 || rows[1].End != 1+len(cluster) {
				t.Fatalf("wrap %q: %v", cluster, rows)
			}
		}
	}
}

func TestEditorPagedSyntaxAndLazyDocument(t *testing.T) {
	source := strings.Repeat("call(1)\n", codeRunPageSize*3)
	st := &CodeEditorState{Text: NewTextBuffer(source)}
	o := CodeEditorOptions{Language: "go", Height: 160}
	build := func() {
		e := CodeEditor("editor", st, o)
		testEditorInput(t, e).measureContent(500)
	}
	build()
	compare := func() {
		t.Helper()
		fresh := &CodeEditorState{Text: NewTextBuffer(st.Text.Snapshot().String())}
		fresh.prepare("go")
		fresh.structure()
		for i, row := range fresh.cache.rows {
			if !slices.Equal(row, st.cache.row(i)) {
				t.Fatalf("stale row %d", i)
			}
		}
		if !slices.Equal(st.bracketPairs, fresh.bracketPairs) {
			t.Fatal("stale brackets")
		}
	}
	for _, line := range []int{0, 63, 64, 65, 127, 128, 511, 512, 513, 1024, 1521, 512, 1536} {
		at := st.Text.Snapshot().RuneOffset(st.Text.Snapshot().LineStart(line))
		before := st.cache
		old := slices.Clone(before.row(line))
		st.Text.ReplaceRange(at, at, "汉字")
		build()
		if st.Text.flat != "" {
			t.Fatal("local edit materialized the document")
		}
		if !slices.Equal(before.row(line), old) {
			t.Fatal("previous syntax mutated")
		}
		compare()
	}
	// A non-local edit falls back to the full incremental lexer, which must
	// take all the patched pages into account.
	st.Text.ReplaceRange(1, 2, "\n")
	build()
	compare()
	st.Text.Undo()
	build()
	compare()
	st.Text.ReplaceRange(513, 514, "x")
	st.Text.ReplaceRange(0, 1, "y")
	build()
	compare()
	if st.Text.String() != st.Text.Snapshot().String() {
		t.Fatal("flatten mismatch")
	}
}
func TestEditorVisiblePaintMatchesFullRows(t *testing.T) {
	doc := "func fn() {\n" + strings.Repeat("\tprint(1) // 中文\n", 1200) + "}\n"
	at := len("func fn() {\n") + len([]rune("\tprint(1) // 中文\n"))*750 + 6
	opts := CodeEditorOptions{Language: "go", Selections: []CodeSelection{{Anchor: at - 10, Caret: at - 2}}, Diagnostics: []CodeDiagnostic{{Start: at - 5, End: at + 2}}}
	s, st, build := editorHarness(t, doc, opts)
	st.Text.Select(at, at)
	if err := s.TextInput("x"); err != nil {
		t.Fatal(err)
	}
	build()
	got, err := s.Render()
	if err != nil {
		t.Fatal(err)
	}
	if st.Text.flat != "" {
		t.Fatal("unwrapped paint materialized full text")
	}
	// A present, inactive fold triggers the shared all-row layout, without
	// changing what should be visible.
	st.Folded = map[int]bool{0: false}
	build()
	want, err := s.Render()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got.Pix, want.Pix) {
		t.Fatal("different primary/secondary caret, token, diagnostic or bracket paint")
	}
}
func TestEditorLazyStringCallbacksAndHistory(t *testing.T) {
	b := NewTextBuffer("a\xffb\r\n")
	if b.String() != "a�b\r\n" || b.prevGrapheme(5) != 3 {
		t.Fatal(b.String())
	}
	var values []string
	b.OnChange = func(text string) {
		if b.String() != text || b.Snapshot().String() != text {
			t.Fatal("inconsistent change")
		}
		values = append(values, text)
	}
	b.Select(0, 1)
	b.Replace("X")
	b.Undo()
	b.Redo()
	if !slices.Equal(values, []string{"X�b\r\n", "a�b\r\n", "X�b\r\n"}) {
		t.Fatal(values)
	}
}
