package baseui

import (
	"errors"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestCodeFindUnicodeWordsCacheAndNavigation(t *testing.T) {
	b := NewTextBuffer("中文 Go go_1 goGo Go中文\r\ngO 你好 e\u0301 👨‍👩‍👦")
	st := &CodeEditorState{Text: b, FindOptions: CodeFindOptions{IgnoreCase: true, WholeWord: true}}
	if n, err := st.FindMatchCount("go"); n != 2 || err != nil {
		t.Fatal(n, err)
	}
	first := st.findIndex
	for _, step := range []struct {
		back bool
		want string
	}{{false, "Go"}, {false, "gO"}, {false, "Go"}, {true, "gO"}} {
		if !st.FindNext("go", step.back) || b.Selected() != step.want || first != st.findIndex {
			t.Fatal(step, b.Selected())
		}
	}
	st.FindOptions = CodeFindOptions{}
	for _, q := range []string{"e", "\u0301", "👦", "\r", "\n"} {
		if n, err := st.FindMatchCount(q); n != 0 || err != nil {
			t.Fatalf("split grapheme %q: %d %v", q, n, err)
		}
	}
	if !st.FindNext("👨‍👩‍👦", false) || b.Selected() != "👨‍👩‍👦" {
		t.Fatal("family not selected")
	}
	b.Replace("gone")
	if n, _ := st.FindMatchCount("👨‍👩‍👦"); n != 0 {
		t.Fatal("stale after edit")
	}
	if !b.Undo() || !st.FindNext("👨‍👩‍👦", false) {
		t.Fatal("undo did not refresh index")
	}
	st.Text = NewTextBuffer("other")
	if st.FindNext("👨‍👩‍👦", false) {
		t.Fatal("stale after buffer replacement")
	}
}

func TestCodeFindAtomicReplacement(t *testing.T) {
	source := "甲 ab-12 AB-34 ab-56"
	b := NewTextBuffer(source)
	scope := CodeSelection{Caret: 2, Anchor: 13}
	st := &CodeEditorState{Text: b, FindOptions: CodeFindOptions{Regexp: true, IgnoreCase: true, Within: &scope}}
	wantSelections := []CodeSelection{{5, 2}, {13, 13}}
	if !st.SetSelections(wantSelections...) {
		t.Fatal("selection")
	}
	const query = `(?P<word>ab)-(\d+)`
	const replacement = `${2}/${word}★`
	changes := 0
	b.OnChange = func(string) { changes++ }
	b.Limit = b.Snapshot().Summary().Runes + 1
	before := b.Snapshot()
	if n, err := st.ReplaceAll(query, replacement); n != 0 || !errors.Is(err, ErrEditLimit) {
		t.Fatal(n, err)
	}
	if _, err := st.ReplaceAll("(", "bad"); err == nil {
		t.Fatal("bad regexp")
	}
	if _, err := st.ReplaceNext(query, "\xff"); !errors.Is(err, ErrInvalidEdit) {
		t.Fatal("bad replacement", err)
	}
	b.SetComposition("未")
	if _, err := st.ReplaceAll(query, replacement); !errors.Is(err, ErrMarkedText) || st.FindNext(query, false) {
		t.Fatal("composition", err)
	}
	b.CancelComposition()
	if !before.Same(b.Snapshot()) || changes != 0 || !slices.Equal(st.Selections(), wantSelections) || b.Undo() {
		t.Fatal("failed edit changed document", st.Selections())
	}
	b.Limit = 0
	if n, err := st.ReplaceAll(query, replacement); n != 2 || err != nil || b.String() != "甲 12/ab★ 34/AB★ ab-56" || changes != 1 {
		t.Fatal(n, err, b.String(), changes)
	}
	if scope.Anchor != 13 || st.FindOptions.Within.Caret != 15 {
		t.Fatal("scope mutation", scope, st.FindOptions.Within)
	}
	if !b.Undo() || b.String() != source || !slices.Equal(st.Selections(), wantSelections) || b.Undo() {
		t.Fatal("undo", st.Selections())
	}
	st.FindOptions.Within = nil
	b.Select(2, 7)
	if ok, err := st.ReplaceNext(query, "$2"); err != nil || !ok || b.String() != "甲 12 AB-34 ab-56" {
		t.Fatal(ok, err, b.String())
	}
	if !b.Undo() || b.Selected() != "ab-12" {
		t.Fatal("restore selection")
	}
	if n, err := st.ReplaceAll(`(?m)^`, "➔"); n != 1 || err != nil || b.String() != "➔"+source {
		t.Fatal("zero width", n, err, b.String())
	}
	st.FindOptions.Within = &CodeSelection{-1, 10}
	if _, err := st.ReplaceAll("ab", "x"); err != ErrInvalidEdit {
		t.Fatal("invalid range", err)
	}
}

func TestCodeFindBarCommandsAndProtection(t *testing.T) {
	for _, dark := range []bool{false, true} {
		s, err := NewSurface(680, 510, NewTheme(dark))
		if err != nil {
			t.Fatal(err)
		}
		b := NewTextBuffer("zero\nabc def abc\nlast")
		state := &CodeEditorState{Text: b}
		var changes []string
		opts := CodeEditorOptions{Height: 290, OnChange: func(x string) { changes = append(changes, x) }}
		build := func() { mount(t, s, CodeEditor("ed", state, opts)) }
		build()
		s.Focus("ed/input")
		b.Select(5, 8)
		s.Key(KeyEvent{Command: true, Key: "f"})
		build()
		if !state.Find.Open || s.Focused() != "ed/find/query" || state.Find.Query.Selected() != "abc" {
			t.Fatal("find focus", s.Focused())
		}
		s.Key(KeyEvent{Key: "Enter"})
		build()
		if b.anchor != 13 || b.caret != 16 {
			t.Fatal("next", b.anchor, b.caret)
		}
		s.SetComposition("候")
		s.Key(KeyEvent{Key: "Escape"})
		build()
		if !state.Find.Open {
			t.Fatal("escape closed while composing")
		}
		s.Key(KeyEvent{Key: "Escape"})
		build()
		if s.Focused() != "ed/input" || state.Find.Open || state.findIndex != nil {
			t.Fatal("close", s.Focused())
		}
		s.Key(KeyEvent{Command: true, Alt: true, Key: "f"})
		build()
		if s.Focused() != "ed/replace/value" {
			t.Fatal("replace focus", s.Focused())
		}
		s.TextInput("long")
		build()
		b.Limit = 22
		click(t, s, "ed/replace/all")
		build()
		if _, ok := s.Bounds("ed/find/error"); !ok || len(changes) != 0 || b.String() != "zero\nabc def abc\nlast" {
			t.Fatal("truncation or missing error", changes, b.String())
		}
		b.Limit = 0
		click(t, s, "ed/replace/all")
		build()
		if len(changes) != 1 || changes[0] != "zero\nlong def long\nlast" || !b.Undo() {
			t.Fatal("replacement", changes, b.String())
		}
		opts.ReadOnly = true
		build()
		if _, ok := s.Bounds("ed/replace/one"); ok {
			t.Fatal("readonly offers replacement")
		}
		s.Focus("ed/input")
		s.Key(KeyEvent{Key: "F3"})
		build()
		if b.Selected() != "abc" {
			t.Fatal("readonly navigation")
		}
		if _, err := s.Render(); err != nil {
			t.Fatal(err)
		}
		opts.ReadOnly = false
		mount(t, s, CodeEditor("ed", state, opts).ReadOnly(true))
		s.Focus("ed/input")
		before := b.Snapshot()
		for _, key := range []string{"Backspace", "Delete", "Enter", "Tab"} {
			s.Key(KeyEvent{Key: key})
		}
		click(t, s, "ed/replace/all")
		if !before.Same(b.Snapshot()) {
			t.Fatal("inherited read-only changed document")
		}
		s.Close()
	}
}

func TestDenseBatchMatchesRuneOracle(t *testing.T) {
	rng := rand.New(rand.NewPCG(378, 17))
	for trial := range 50 {
		source := strings.Repeat("abcdef\n", 200)
		if trial%2 != 0 {
			source = strings.Repeat("字ab😃cd\n", 200)
		}
		runes := []rune(source)
		var edits []CodeEdit
		var want strings.Builder
		last := 0
		for i := 0; i < len(runes)-6; i += 7 {
			at := i + rng.IntN(3)
			e := CodeEdit{at, at + rng.IntN(4), []string{"", "文", "\n", "🙂xyz"}[rng.IntN(4)]}
			edits = append(edits, e)
			want.WriteString(string(runes[last:at]))
			want.WriteString(e.Text)
			last = e.End
		}
		want.WriteString(string(runes[last:]))
		b := NewTextBuffer(source)
		st := &CodeEditorState{Text: b}
		before := b.Snapshot()
		if err := st.ApplyEdits(before, edits); err != nil || b.String() != want.String() || b.Snapshot().Summary().Runes != utf8.RuneCountInString(want.String()) {
			t.Fatal(trial, err)
		}
		if !b.Undo() || !b.Snapshot().Same(before) || !b.Redo() || b.String() != want.String() {
			t.Fatal("history", trial)
		}
	}
}
