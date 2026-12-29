package baseui

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/herlanai/omnigo/omniui/baseui/internal/paintcmd"
	"golang.org/x/image/math/fixed"
)

func TestUpdateMountedText(t *testing.T) {
	s := surface(t)
	builder := Text("v", "a").Width(68).Height(24)
	root := Row("row", builder, Text("label", "name").Label("custom"))
	mount(t, s, root)
	before, err := s.Render()
	if err != nil {
		t.Fatal(err)
	}
	old := s.Accessibility()
	oldBounds, _ := s.Bounds("label")
	s.TakeDirty()
	if err := s.UpdateText("v", "99"); err != nil || !s.TakeDirty() {
		t.Fatal(err)
	}
	newBounds, _ := s.Bounds("label")
	after, err := s.Render()
	if err != nil || oldBounds != newBounds || bytes.Equal(before.Pix, after.Pix) {
		t.Fatal("paint/geometry", err)
	}
	if s.UpdateText("row", "no") == nil || s.UpdateText("missing", "no") == nil {
		t.Fatal("invalid label")
	}
	if err := s.UpdateText("label", "value"); err != nil {
		t.Fatal(err)
	}
	state := s.AppendAccessibility(old[:0:0])
	if old[0].Value != "a" || state[0].Label != "99" || state[1].Label != "custom" || state[1].Value != "value" {
		t.Fatal(old, state)
	}
	mount(t, s, root)
	if s.Accessibility()[0].Value != "a" {
		t.Fatal("builder mutated")
	}
}

func TestVirtualTextListNavigation(t *testing.T) {
	s := surface(t)
	state := &VirtualListState{}
	called := 0
	o := VirtualListOptions{Count: 1000000, RowHeight: 32, Height: 128, Label: func(i int) string { called++; return "entry" }, Disabled: func(i int) bool { return i == 1 }}
	mount(t, s, VirtualTextList("list", state, o))
	if called != 4 || !s.Focus("list/item/0/select") {
		t.Fatal(called)
	}
	if err := s.Key(KeyEvent{Key: "Down"}); err != nil {
		t.Fatal(err)
	}
	mount(t, s, VirtualTextList("list", state, o))
	if state.Selected != "2" || s.Focused() != "list/item/2/select" {
		t.Fatal(state.Selected, s.Focused())
	}
	if err := s.Key(KeyEvent{Key: "End"}); err != nil {
		t.Fatal(err)
	}
	mount(t, s, VirtualTextList("list", state, o))
	if state.Selected != "999999" || called != 12 {
		t.Fatal(state.Selected, called)
	}
}

func TestGlyphCacheSubpixelAndAtlas(t *testing.T) {
	f := richFace(0, 17).(*fallbackFace)
	defer f.Close()
	for _, at := range []fixed.Point26_6{{X: 17, Y: 1301}, {X: -47, Y: 1365}, {X: 23, Y: 1301}, {X: 17, Y: 1301}} {
		rect, mask, p, a, ok := f.Glyph(at, 'A')
		want, src, q, b, found := f.primary.Glyph(at, 'A')
		if !ok || !found || a != b || rect != want {
			t.Fatal("glyph bounds", rect, want)
		}
		for y := 0; y < rect.Dy(); y++ {
			for x := 0; x < rect.Dx(); x++ {
				if mask.At(p.X+x, p.Y+y) != src.At(q.X+x, q.Y+y) {
					t.Fatal("glyph coverage", at, x, y)
				}
			}
		}
	}
	if len(f.glyphs) != 2 {
		t.Fatal("integer translation lost cache", len(f.glyphs))
	}
	batch := &paintBatch{}
	painter := Painter{face: f, batch: batch}
	for _, x := range []int{4, 40} {
		painter.glyphs(fixed.P(x, 24), image.Rect(0, 0, 100, 60), "A", color.NRGBA{A: 255})
	}
	if len(batch.frame.Commands) != 2 || batch.frame.Commands[0].Offset != batch.frame.Commands[1].Offset {
		t.Fatal("duplicate mask upload")
	}
}

func TestScrollVirtualTextListMatchesMount(t *testing.T) {
	s, full := surface(t), surface(t)
	var state, ref VirtualListState
	calls := 0
	o := VirtualListOptions{Count: 1000000, Height: 128, RowHeight: 32, Overscan: 1, Label: func(i int) string { calls++; return "R" + strconv.Itoa(i) }, Disabled: func(i int) bool { return i%3 == 0 }}
	mount(t, s, VirtualTextList("v", &state, o))
	for _, y := range []float64{32, 64, 51.5, 123456, 1e9, -2} {
		calls = 0
		if err := s.ScrollVirtualTextList("v", y); err != nil {
			t.Fatal(err)
		}
		if y == 32 && calls != 1 {
			t.Fatal("unnecessary labels", calls)
		}
		ref.Scroll.Y = y
		mount(t, full, VirtualTextList("v", &ref, o))
		a, err := s.Render()
		if err != nil {
			t.Fatal(err)
		}
		b, err := full.Render()
		if err != nil || !bytes.Equal(a.Pix, b.Pix) || !slices.Equal(s.Accessibility(), full.Accessibility()) {
			t.Fatal("mismatch", y, err)
		}
	}
	if !s.Focus("v/item/1/select") || s.ScrollVirtualTextList("v", 320) != nil || s.Focused() != "" {
		t.Fatal("focus after scrolling", s.Focused())
	}
	if !s.Focus("v/item/10/select") || s.Key(KeyEvent{Key: "Down"}) != nil || state.Selected != "11" {
		t.Fatal("row action", state)
	}
}
func TestScrollVirtualTextListRejectsInvalidUpdates(t *testing.T) {
	s := surface(t)
	var state VirtualListState
	mount(t, s, Column("r", VirtualTextList("v", &state, VirtualListOptions{Count: 8, RowHeight: 32, Height: 64}), Text("v/item/2/select", "other").Hidden(true)))
	for _, y := range []float64{32, math.NaN()} {
		if s.ScrollVirtualTextList("v", y) == nil || state.Scroll.Y != 0 {
			t.Fatal(y, state)
		}
	}
	if s.ScrollVirtualTextList("r", 0) == nil {
		t.Fatal("accepted non-list")
	}
}

func TestAccessibilityRevision(t *testing.T) {
	s := surface(t)
	mount(t, s, Column("r", Text("t", "A").Label("A"), Button("b", "action", func() {}).Animate(true)))
	r := s.AccessibilityRevision()
	if r == 0 || s.Advance(time.Second) != nil || s.AccessibilityRevision() != r {
		t.Fatal("paint clock")
	}
	if s.UpdateText("t", "B") != nil || s.AccessibilityRevision() == r || s.Accessibility()[0].Label != "A" {
		t.Fatal("text revision or explicit label")
	}
	r = s.AccessibilityRevision()
	if !s.Focus("b") || s.AccessibilityRevision() == r {
		t.Fatal("focus revision")
	}
	mount(t, s, Input("input", "label", NewTextBuffer("abc")))
	if s.AccessibilityRevision() != 0 {
		t.Fatal("externally mutable text")
	}
}

// Includes measurement and GPU command generation, excluding driver work.
func BenchmarkRetainedVirtualTextList(b *testing.B) {
	s := surface(b)
	var state VirtualListState
	mount(b, s, VirtualTextList("v", &state, VirtualListOptions{Count: 1000000, RowHeight: 32, Height: 480, Label: func(i int) string { return "Row " + strconv.Itoa(i) }}))
	s.SetRenderer(testRenderer(func(_ *image.RGBA, f paintcmd.Frame) error {
		if len(f.Commands) == 0 {
			b.Fatal("empty list frame")
		}
		return nil
	}))
	dst := image.NewRGBA(image.Rect(0, 0, 1280, 960))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := s.ScrollVirtualTextList("v", float64(i%999980)*32); err != nil {
			b.Fatal(err)
		}
		if err := s.RenderScaledInto(dst, 2, nil); err != nil {
			b.Fatal(err)
		}
	}
}

func TestAnimationPointerInvalidation(t *testing.T) {
	s := surface(t)
	mount(t, s, Button("a", "animated", func() {}).Animate(true))
	move := func(now time.Duration) bool {
		if err := s.AdvanceForInput(now); err != nil {
			t.Fatal(err)
		}
		if err := s.Pointer(PointerEvent{Kind: "move", X: 10, Y: 10}); err != nil {
			t.Fatal(err)
		}
		return s.TakeDirty()
	}
	s.TakeDirty()
	if !move(time.Millisecond) || move(2*time.Millisecond) {
		t.Fatal("hover should invalidate only once")
	}
	if s.Advance(3*time.Millisecond) != nil || !s.TakeDirty() {
		t.Fatal("lost display tick")
	}
}

func TestBracketIndexLanguageAndOffsets(t *testing.T) {
	s := &CodeEditorState{Text: NewTextBuffer("界([x]){")}
	CodeEditor("ed", s, CodeEditorOptions{})
	for _, p := range [][2]int{{3, 7}, {4, 6}, {6, 4}, {7, 3}} {
		if got, ok := s.bracketAt(p[0]); !ok || got != p[1] {
			t.Fatal(p, got, ok)
		}
	}
	if _, ok := s.bracketAt(8); ok {
		t.Fatal("unmatched opener")
	}
	if a, b, ok := s.EnclosingSelection(3, 4); !ok || a != 2 || b != 5 {
		t.Fatal(a, b, ok)
	}
	s.Text.Set("// (x)")
	CodeEditor("ed", s, CodeEditorOptions{})
	if _, ok := s.bracketAt(3); !ok {
		t.Fatal("plain text bracket")
	}
	CodeEditor("ed", s, CodeEditorOptions{Language: "go"})
	if _, ok := s.bracketAt(3); ok {
		t.Fatal("comment bracket after changing language")
	}
	s.Text.Set("f()")
	CodeEditor("ed", s, CodeEditorOptions{Language: "go"})
	if got, ok := s.bracketAt(1); !ok || got != 2 {
		t.Fatal("edit", got, ok)
	}
}

func TestRenderWindowWithoutLayer(t *testing.T) {
	s := surface(t)
	mount(t, s, Text("t", "readback"))
	a, err := s.RenderWindow(2)
	if err != nil || a == nil {
		t.Fatal("missing fallback", err)
	}
	b, err := s.RenderScaled(2, nil)
	if err != nil || !bytes.Equal(a.Pix, b.Pix) {
		t.Fatal("fallback pixels", err)
	}
}

func TestScrollVirtualCustomRowsMatchesMount(t *testing.T) {
	for _, dark := range []bool{false, true} {
		s, _ := NewSurface(360, 250, NewTheme(dark))
		full, _ := NewSurface(360, 250, NewTheme(dark))
		defer s.Close()
		defer full.Close()
		var state, reference VirtualListState
		calls := 0
		o := VirtualListOptions{Count: 100000, Height: 200, RowHeight: 56, Overscan: 1, Disabled: func(i int) bool { return i%5 == 0 }}
		view := func(v *VirtualListState) *Element {
			list := VirtualList("list", v, o, func(id string, i int) *Element {
				calls++
				return Row(id, Text(id+"/name", strconv.Itoa(i)).Width(70), Text(id+"/label", "文档")).Height(24)
			})
			return Column("root", list, Button("other", "Other", nil))
		}
		mount(t, s, view(&state))
		for _, y := range []float64{8, 56, 112, 111.5, 99999999, 55.125, -1} {
			calls = 0
			if err := s.ScrollVirtualList("list", y); err != nil {
				t.Fatal(y, err)
			}
			if (y == 8 && calls != 0) || (y == 56 && calls != 1) {
				t.Fatalf("built %d rows scrolling to %v", calls, y)
			}
			reference.Scroll.Y = y
			mount(t, full, view(&reference))
			got, err := s.Render()
			if err != nil {
				t.Fatal(err)
			}
			want, err := full.Render()
			if err != nil || !bytes.Equal(got.Pix, want.Pix) || !slices.Equal(s.Accessibility(), full.Accessibility()) {
				t.Fatalf("differential scroll failed, y=%v dark=%t err=%v", y, dark, err)
			}
		}
		if !s.Focus("list/item/1/select") || s.Key(KeyEvent{Key: "Down"}) != nil || state.Selected != "2" {
			t.Fatal("focus or selection")
		}
		if err := s.ScrollVirtualList("list", 0); err != nil || s.Focused() != "list/item/2/select" {
			t.Fatal(err, s.Focused())
		}
		if err := s.Wheel(WheelEvent{X: 10, Y: 80, DeltaY: 4000}); err != nil || state.Scroll.Y != 4000 || s.Focused() != "" {
			t.Fatal(err, state.Scroll.Y, s.Focused())
		}
		if _, ok := s.Bounds("list/item/72/content/label"); !ok {
			t.Fatal("wheel left blank viewport")
		}
	}
}

func TestScrollVirtualCustomRowsFailureAndInheritance(t *testing.T) {
	s := surface(t)
	state := &VirtualListState{}
	o := VirtualListOptions{Count: 1000, Height: 112, RowHeight: 56}
	build := func() *Element {
		return Column("r", Text("hidden", "duplicate").Hidden(true), VirtualList("v", state, o, func(id string, i int) *Element {
			switch i {
			case 2:
				return Text("hidden", "collides")
			case 6:
				panic("bad row")
			}
			return Text(id, "ok")
		}))
	}
	mount(t, s, build())
	before := s.Accessibility()
	for _, y := range []float64{56, 336, math.NaN()} {
		if err := s.ScrollVirtualList("v", y); err == nil || state.Scroll.Y != 0 || !slices.Equal(before, s.Accessibility()) {
			t.Fatal("failed scroll changed view", y, err)
		}
	}
	if s.ScrollVirtualTextList("v", 0) == nil || s.ScrollVirtualList("r", 10) == nil {
		t.Fatal("wrong control accepted")
	}
	for _, root := range []*Element{build().Disabled(true), build().ReadOnly(true)} {
		mount(t, s, root)
		if err := s.ScrollVirtualList("v", 560); err != nil || state.Scroll.Y != 0 {
			t.Fatal("inactive scroll", err, state.Scroll.Y)
		}
	}
}
