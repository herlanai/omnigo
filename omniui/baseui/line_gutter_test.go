package baseui

import (
	"image/color"
	"math"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestCodeGutterVisibleActionsAndHints(t *testing.T) {
	s := surface(t)
	text := NewTextBuffer("one\ntwo\n" + strings.Repeat("very long literal ", 70) + "\n" + strings.Repeat("next\n", 10000))
	text.Select(0, 0)
	st := &CodeEditorState{Text: text}
	var called []int
	ink := color.NRGBA{203, 15, 111, 255}
	marks := map[int]GutterMark{0: {Color: ink, Label: "Bookmark"}, 1: {Icon: menuTestIcon{}, Label: "Diagnostic"}}
	cfg := CodeEditorOptions{Height: 220, Gutter: &LineGutter{Marks: marks, OnClick: func(line int) { called = append(called, line) }}}
	root := CodeEditor("src", st, cfg)
	delete(marks, 0)
	mount(t, s, root)
	const id = "src/scroll/gutter/source/0"
	first, ok := s.Bounds(id)
	if !ok || len(s.entries) > 30 {
		t.Fatal(first, ok, len(s.entries))
	}
	a, ok := s.AccessibilityByID(id)
	if !ok || !a.CanPress || !strings.Contains(a.Label, "Bookmark") || a.Parent != "src/scroll" {
		t.Fatal(a)
	}
	frame, err := s.Render()
	if err != nil {
		t.Fatal(err)
	}
	if c := frame.RGBAAt(int(first.X+first.W/2), int(first.Y+first.H/2)); c != color.RGBA(ink) {
		t.Fatalf("ink %v", c)
	}
	if err := s.Pointer(PointerEvent{Kind: "move", X: first.X + 5, Y: first.Y + 5}); err != nil {
		t.Fatal(err)
	}
	if err := s.Advance(499 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Bounds(id + "/tip"); ok {
		t.Fatal("early tooltip")
	}
	if err := s.Advance(500 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Bounds(id + "/tip"); !ok {
		t.Fatal("missing tooltip")
	}
	if err := s.Key(KeyEvent{Key: "Escape"}); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Bounds(id + "/tip"); ok {
		t.Fatal("Escape")
	}
	click(t, s, id)
	if err := s.Key(KeyEvent{Key: "Down"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Key(KeyEvent{Key: "Enter"}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(called, []int{0, 1}) {
		t.Fatal(called, s.Focused())
	}
	if err := s.ScrollTo("src/scroll", 200, 0); err != nil {
		t.Fatal(err)
	}
	if r, _ := s.Bounds(id); r != first || st.Scroll.X <= 0 {
		t.Fatal("gutter scrolled horizontally", r, first, st.Scroll)
	}
	for _, kind := range []string{"down", "cancel", "up"} {
		if err := s.Pointer(PointerEvent{Kind: kind, X: first.X + 5, Y: first.Y + 5}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.ScrollTo("src/scroll", 0, 1e9); err != nil {
		t.Fatal(err)
	}
	if _, mounted := s.Bounds(id); mounted || len(s.entries) > 30 {
		t.Fatal("offscreen entries", len(s.entries))
	}
	if _, mounted := s.Bounds("src/scroll/gutter/source/10002"); !mounted {
		t.Fatal("missing last nonempty row")
	}
	if len(called) != 2 {
		t.Fatal("cancel fired", called)
	}
	if err := s.Mount(Column("root", root, Text(id, "collision"))); err == nil {
		t.Fatal("reserved slot shadowed")
	}
	if _, ok := s.Bounds("src/scroll/gutter/source/10002"); !ok {
		t.Fatal("failed mount replaced old tree")
	}
}

func TestCodeGutterWrapFoldCompositionAndDisabled(t *testing.T) {
	s := surface(t)
	state := &CodeEditorState{Text: NewTextBuffer("func f() {\n  " + strings.Repeat("word ", 35) + "\n}\nlast")}
	state.Text.Select(0, 0)
	cfg := CodeEditorOptions{Language: "go", SoftWrap: true, Height: 360, Gutter: &LineGutter{OnClick: func(line int) { t.Fatalf("unexpected callback %d", line) }}}
	view := func() *Element { return CodeEditor("c", state, cfg) }
	const name = "c/scroll/gutter/source/"
	mount(t, s, view())
	one, ok := s.Bounds(name + "1")
	two, ok2 := s.Bounds(name + "2")
	if !ok || !ok2 || two.Y-one.Y < one.H*2-1 {
		t.Fatal("wrapped continuation", one, two)
	}
	if !state.ToggleFold(0) {
		t.Fatal("fold")
	}
	mount(t, s, view())
	if _, ok := s.Bounds(name + "1"); ok {
		t.Fatal("folded row")
	}
	if _, ok := s.Bounds(name + "3"); !ok {
		t.Fatal("source line identity lost")
	}
	mount(t, s, view().Disabled(true))
	click(t, s, name+"0")
	if s.Focus(name + "0") {
		t.Fatal("disabled focus")
	}
	mount(t, s, view().ReadOnly(true))
	click(t, s, name+"0")
	mount(t, s, view())
	if !s.Focus("c/input") {
		t.Fatal("focus")
	}
	s.SetComposition("拼音")
	mount(t, s, view())
	if _, ok := s.Bounds(name + "0"); ok {
		t.Fatal("gutter action during composition")
	}
	if state.Text.Composition() != "拼音" {
		t.Fatal("lost preedit")
	}
	s.CancelComposition()
	mount(t, s, view())
	if _, ok := s.Bounds(name + "0"); !ok {
		t.Fatal("missing restored gutter")
	}
}

func TestDiffSourceGuttersAndOverview(t *testing.T) {
	for _, dark := range []bool{false, true} {
		s, err := NewSurface(900, 560, NewTheme(dark))
		if err != nil {
			t.Fatal(err)
		}
		st := &DiffState{Old: "same\nold\nold2\ncommon\n" + strings.Repeat("same\n", 300) + "tail\n", New: "same\nnew\ncommon\n" + strings.Repeat("same\n", 300) + "insert\ntail\n"}
		var old, new []int
		st.OldGutter = &LineGutter{OnClick: func(i int) { old = append(old, i) }}
		st.NewGutter = &LineGutter{OnClick: func(i int) { new = append(new, i) }}
		show := func() { mount(t, s, DiffReview("d", st, 290)) }
		const name = "d/scroll/gutter/"
		show()
		click(t, s, name+"old/1")
		click(t, s, name+"new/1")
		if !slices.Equal(old, []int{1}) || !slices.Equal(new, []int{1}) {
			t.Fatal(old, new)
		}
		left, _ := s.Bounds(name + "old/1")
		right, _ := s.Bounds(name + "new/1")
		if left.Y != right.Y || right.X-left.X < 300 {
			t.Fatal(left, right)
		}
		if got := st.indexRows(); len(got.marks) != 2 || got.starts[0] != 1 || got.marks[0].End != 3/float64(len(st.layoutRows())) {
			t.Fatal(got)
		}
		st.ToggleLayout()
		show()
		left, _ = s.Bounds(name + "old/1")
		right, _ = s.Bounds(name + "new/1")
		if left.Y >= right.Y || right.X-left.X != lineGutterWidth {
			t.Fatal(left, right)
		}
		if got := st.indexRows(); len(got.marks) != 2 || got.marks[0].End != 4/float64(len(st.layoutRows())) {
			t.Fatal(got)
		}
		click(t, s, name+"old/2")
		click(t, s, name+"new/2")
		if !slices.Equal(old, []int{1, 2}) || !slices.Equal(new, []int{1, 2}) {
			t.Fatal(old, new)
		}
		ink := color.NRGBA{231, 42, 143, 255}
		st.ScrollMarks = []ScrollMark{{Start: .5, Color: ink}}
		show()
		st.ScrollMarks[0].Color = color.NRGBA{}
		track, _ := s.scrollbar(s.entries[s.index["d/scroll"]], false)
		frame, err := s.Render()
		if err != nil {
			t.Fatal(err)
		}
		x, y := track.X+1, track.Y+math.Floor(track.H*.5)+1
		if c := frame.RGBAAt(int(x), int(y)); c != color.RGBA(ink) {
			t.Fatalf("track %v: expected %v got %v", track, ink, c)
		}
		for _, kind := range []string{"down", "up"} {
			if e := s.Pointer(PointerEvent{X: x, Y: y, Kind: kind}); e != nil {
				t.Fatal(e)
			}
		}
		if st.Scroll.Y < st.Scroll.maxY*.4 || st.Scroll.Y > st.Scroll.maxY*.6 {
			t.Fatal("noninteractive scroll track", st.Scroll)
		}
		st.move(1)
		show()
		if st.Scroll.Y != st.Scroll.maxY {
			t.Fatal("did not reveal last hunk")
		}
		st.HideOverview = true
		show()
		if got := s.entries[s.index["d/scroll"]].element.scrollDecor.marks; len(got) != 1 {
			t.Fatal(got)
		}
		st.HideOverview = false
		if !st.RevertHunks(0, 1) || len(st.indexRows().marks) != 0 || !st.Undo() || len(st.indexRows().marks) != 2 {
			t.Fatal("stale overview")
		}
		s.Close()
	}
}

func TestScrollMarksValidate(t *testing.T) {
	for _, m := range []ScrollMark{{Start: math.NaN()}, {End: math.Inf(1)}, {Start: -.01}, {Start: 1.1}, {Start: .8, End: .1}, {End: 1.1}} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("accepted invalid mark %+v", m)
				}
			}()
			ScrollArea("s", &ScrollState{}).ScrollMarks([]ScrollMark{m})
		}()
	}
}
