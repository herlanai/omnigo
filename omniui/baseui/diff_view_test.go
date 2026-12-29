package baseui

import (
	"strings"
	"testing"
	"time"
)

func TestDiffRevertExactLinesAndUndo(t *testing.T) {
	for _, pair := range [][2]string{{"", ""}, {"", "hello\n"}, {"old\n", ""}, {"a\r\nb\r\n", "a\r\nc\r\n"}, {"a\nb", "a\nb\n"}, {"a\nx\nb\ny\nc\n", "a\nX\nb\nY\nc\n"}, {strings.Repeat("old\n", 1100), strings.Repeat("new\n", 1100)}} {
		s := &DiffState{Old: pair[0], New: pair[1]}
		count := len(s.Hunks())
		for len(s.Hunks()) > 0 {
			if !s.Revert(0) {
				t.Fatal("revert failed")
			}
		}
		if s.New != s.Old {
			t.Fatalf("lost line endings: %q != %q", s.New, s.Old)
		}
		for i := 0; i < count; i++ {
			if !s.Undo() {
				t.Fatal("missing undo")
			}
		}
		if s.New != pair[1] {
			t.Fatal("undo lost source")
		}
		if s.Revert(-1) || s.Revert(len(s.Hunks())) {
			t.Fatal("invalid hunk")
		}
	}
	s := &DiffState{Old: "a\nx\nb\ny\nc", New: "a\nX\nb\nY\nc"}
	h := s.Hunks()
	if len(h) != 2 || h[0] != (DiffHunk{1, 2, 1, 2}) || h[1] != (DiffHunk{3, 4, 3, 4}) {
		t.Fatal(h)
	}
	h[0].OldStart = 100
	if s.Hunks()[0].OldStart != 1 {
		t.Fatal("escaped state")
	}
	s.SetText("new", "new")
	if len(s.Hunks()) != 0 || s.Undo() {
		t.Fatal("stale history")
	}
}
func TestDiffViewActionsAndReadOnly(t *testing.T) {
	for _, dark := range []bool{false, true} {
		for _, withIcons := range []bool{false, true} {
			s, err := NewSurface(720, 480, NewTheme(dark))
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			state := &DiffState{Old: "a\nx\nb\ny\nc", New: "a\nX\nb\nY\nc"}
			if withIcons {
				icon := menuTestIcon{}
				state.ToolbarIcons = &DiffToolbarIcons{icon, icon, icon, icon, icon}
			}
			calls := 0
			build := func() *Element { return DiffView("diff", state, 200, func(string) { calls++ }) }
			mount(t, s, build())
			click(t, s, "diff/next")
			if state.Current != 1 {
				t.Fatal("navigation")
			}
			mount(t, s, build())
			click(t, s, "diff/revert")
			if state.New != "a\nX\nb\ny\nc" || calls != 1 {
				t.Fatal("revert action", state.New)
			}
			mount(t, s, build())
			click(t, s, "diff/undo")
			if state.New != "a\nX\nb\nY\nc" {
				t.Fatal("undo action")
			}
			for _, blocked := range []*Element{build().Disabled(true), build().ReadOnly(true)} {
				mount(t, s, blocked)
				click(t, s, "diff/revert")
				if calls != 2 {
					t.Fatal("blocked mutation")
				}
			}
			mount(t, s, build())
			click(t, s, "diff/layout")
			if !state.Unified {
				t.Fatal("layout")
			}
			mount(t, s, build())
			if _, err := s.RenderScaled(1.25, nil); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestDiffToolbarOptionalIconsAndTooltip(t *testing.T) {
	surface := surface(t)
	icon := menuTestIcon{}
	state := &DiffState{Old: "old", New: "new", ToolbarIcons: &DiffToolbarIcons{Previous: icon, Next: icon, Layout: icon, Revert: icon}}
	mount(t, surface, DiffView("diff", state, 200, nil))
	for _, id := range []string{"previous", "next", "layout", "revert"} {
		box, ok := surface.Bounds("diff/" + id)
		if !ok || box.W != 32 || box.H != 32 {
			t.Fatalf("%s box=%+v", id, box)
		}
		element := surface.entries[surface.index["diff/"+id]].element
		if element.text != "" || element.iconOptions.Size != 18 || element.variant != Ghost || *element.radius != 6 {
			t.Fatalf("%s icon appearance incorrect", id)
		}
	}
	undo := surface.entries[surface.index["diff/undo"]].element
	if undo.text != "Undo" || undo.iconSource != nil {
		t.Fatal("nil icon did not retain text fallback")
	}
	box, _ := surface.Bounds("diff/layout")
	surface.Pointer(PointerEvent{Kind: "move", X: box.X + 16, Y: box.Y + 16})
	surface.Advance(500 * time.Millisecond)
	if _, ok := surface.Bounds("diff/layout/tooltip"); !ok {
		t.Fatal("icon tooltip missing")
	}
	click(t, surface, "diff/layout")
	if !state.Unified {
		t.Fatal("icon lost action")
	}
}

func TestDiffBatchRevertHistory(t *testing.T) {
	const old = "start\r\nold\r\nmid\r\nsecond\nend\ntail"
	const next = "start\r\nNEW\r\nmid\r\nend\nadded\ntail"
	s := &DiffState{Old: old, New: next, Current: 1}
	if s.Coarse() || len(s.Hunks()) != 3 {
		t.Fatal(s.Hunks())
	}
	for _, indices := range [][]int{nil, {1, 3}, {0, 0}, {0, -1}} {
		if s.RevertHunks(indices...) || s.New != next || s.Undo() || s.Redo() {
			t.Fatal("invalid transaction", indices)
		}
	}
	indices := []int{2, 0}
	if !s.RevertHunks(indices...) || indices[0] != 2 || s.New != "start\r\nold\r\nmid\r\nend\ntail" {
		t.Fatal(s.New)
	}
	partial := s.New
	if !s.Undo() || s.Current != 1 || s.New != next || s.Undo() {
		t.Fatal("undo", s.New, s.Current)
	}
	if s.RevertHunks(0, 0) || !s.Redo() || s.New != partial || s.Redo() {
		t.Fatal("redo", s.New)
	}
	if !s.Undo() || !s.RevertHunks(2, 0, 1) || s.New != old || s.Redo() || !s.Undo() {
		t.Fatal(s.New)
	}
	s.New = "external replacement"
	if s.Redo() || s.Undo() || s.New != "external replacement" {
		t.Fatal("stale history")
	}
	s.SetText(strings.Repeat("x\n", 2000), strings.Repeat("y\n", 2000))
	if !s.Coarse() || !s.Revert(0) || s.Coarse() || !s.Undo() || !s.Coarse() {
		t.Fatal("coarse indicator")
	}
}

func TestDiffScrollAndLayoutAnchor(t *testing.T) {
	left := strings.Repeat("left\n", 20) + "one\nkeep\ntwo\n" + strings.Repeat("line\n", 25) + strings.Repeat("中", 140)
	right := strings.ReplaceAll(strings.ReplaceAll(left, "one", "ONE"), "two", "TWO")
	for _, dark := range []bool{false, true} {
		s, _ := NewSurface(610, 420, NewTheme(dark))
		st := &DiffState{Old: left, New: right}
		var changed []string
		build := func() *Element { return DiffView("v", st, 160, func(text string) { changed = append(changed, text) }) }
		mount(t, s, build())
		xmax, ymax := st.Scroll.Limits()
		if xmax < 100 || ymax < 200 {
			t.Fatal(xmax, ymax)
		}
		if err := s.ScrollTo("v/scroll", 20, 21*24+7); err != nil {
			t.Fatal(err)
		}
		click(t, s, "v/layout")
		mount(t, s, build())
		if !st.Unified || st.Scroll.X != 20 || st.Scroll.Y != 22*24+7 {
			t.Fatal(st.Scroll)
		}
		click(t, s, "v/layout")
		mount(t, s, build())
		if st.Unified || st.Scroll.Y != 21*24+7 {
			t.Fatal(st.Scroll)
		}
		st.ToggleLayout()
		st.move(1)
		if st.Current != 1 || st.Scroll.Y != 23*24 {
			t.Fatal(st.Current, st.Scroll)
		}
		mount(t, s, build())
		click(t, s, "v/revert")
		mount(t, s, build())
		click(t, s, "v/undo")
		mount(t, s, DiffReview("v", st, 160))
		click(t, s, "v/redo")
		if st.New != right || len(changed) != 2 {
			t.Fatal("review allowed redo")
		}
		mount(t, s, build())
		click(t, s, "v/redo")
		if len(changed) != 3 || changed[0] != changed[2] || st.New != changed[2] {
			t.Fatal(changed)
		}
		mount(t, s, build())
		xmax, ymax = st.Scroll.Limits()
		if err := s.ScrollTo("v/scroll", xmax, ymax); err != nil {
			t.Fatal(err)
		}
		if _, err := s.RenderScaled(2, nil); err != nil {
			t.Fatal(err)
		}
		s.Close()
	}
}
