package baseui

import (
	"bytes"
	"image"
	"image/color"
	"math/rand/v2"
	"testing"
)

func TestRoundedSpansMatchScalar(t *testing.T) {
	rng := rand.New(rand.NewPCG(7, 22))
	for _, scale := range []float64{.75, 1, 1.25, 1.5, 2, 3} {
		for i := range 64 {
			r := Rect{rng.Float64()*8 - 4, rng.Float64()*6 - 3, rng.Float64() * 46, rng.Float64() * 37}
			radius, width := rng.Float64()*25, rng.Float64()*4+.1
			a, b := image.NewRGBA(image.Rect(0, 0, 96, 80)), image.NewRGBA(image.Rect(0, 0, 96, 80))
			p := Painter{image: a, clip: Rect{.25, .5, 36.75, 30.25}, scale: scale}
			q := p
			q.image = b
			fill := color.NRGBA{25, 85, 175, 255}
			stroke := color.NRGBA{210, 200, 195, 141}
			p.Fill(r, fill, radius)
			q.raster(r, fill, func(x, y float64) float64 { return roundedDistance(r, radius, x, y) })
			if !bytes.Equal(a.Pix, b.Pix) {
				t.Fatalf("fill scale %g iteration %d rect %+v", scale, i, r)
			}
			p.Stroke(r, stroke, radius, width)
			inner := r.inset(width)
			q.raster(r, stroke, func(x, y float64) float64 {
				d := roundedDistance(r, radius, x, y)
				if inner.W <= 0 || inner.H <= 0 {
					return d
				}
				return max(d, -roundedDistance(inner, max(0, radius-width), x, y))
			})
			if !bytes.Equal(a.Pix, b.Pix) {
				t.Fatalf("stroke scale %g iteration %d rect %+v", scale, i, r)
			}
		}
	}
}

func TestNativeSelectPresenterLifecycle(t *testing.T) {
	s := surface(t)
	state := &SelectState{Value: "a"}
	options := []Option{{ID: "a", Label: "A"}, {ID: "b", Label: "B", Disabled: true}, {ID: "c", Label: "C"}}
	calls, presents := 0, 0
	view := func() *Element { return NativeSelect("pick", "Pick", state, options, func(string) { calls++ }) }
	mount(t, s, view())
	trigger, _ := s.Bounds("pick/trigger")
	s.SetNativeSelectPresenter(func(items []MenuItem, x, y float64) bool {
		presents++
		if x != trigger.X || y != trigger.Y+trigger.H || len(items) != 3 || !*items[0].Checked || !items[1].Disabled {
			t.Fatal("incorrect anchor or native options")
		}
		switch presents {
		case 1: // cancel
		case 2:
			items[1].Action()
		case 3:
			items[2].Action()
			mount(t, s, view().ReadOnly(true))
		case 4:
			items[2].Action()
		}
		return true
	})
	for range 3 {
		click(t, s, "pick/trigger")
		if state.Open || calls != 0 || state.Value != "a" {
			t.Fatal("stale or disabled result committed")
		}
	}
	click(t, s, "pick/trigger")
	mount(t, s, view().Disabled(true))
	click(t, s, "pick/trigger")
	if presents != 3 {
		t.Fatal("disabled or read-only select opened")
	}
	mount(t, s, view())
	s.Focus("pick/trigger")
	if err := s.Key(KeyEvent{Key: "Down"}); err != nil {
		t.Fatal(err)
	}
	if state.Value != "c" || state.Open || calls != 1 {
		t.Fatal("native commit failed")
	}
	s.SetNativeSelectPresenter(nil)
	mount(t, s, view())
	click(t, s, "pick/trigger")
	mount(t, s, view())
	if !state.Open || s.Focused() != "pick/option/c" {
		t.Fatal("fallback selection or focus missing", s.Focused())
	}
}

func TestGroupKeyboardAndAlignment(t *testing.T) {
	s := surface(t)
	options := []Option{{ID: "a", Label: "First"}, {ID: "b", Label: "Second", Disabled: true}, {ID: "c", Label: "Third"}}
	calls := 0
	view := func() *Element {
		return Column("root", ToggleGroup("g", "Group", nil, options, func(string, bool) { calls++ }), Accordion("a", []AccordionItem{{ID: "one", Title: "One", Content: Text("1", "First")}, {ID: "two", Title: "Two", Content: Text("2", "Second"), Disabled: true}, {ID: "three", Title: "Three", Content: Text("3", "Third")}}, nil, false, nil))
	}
	mount(t, s, view())
	a, _ := s.Bounds("g/a")
	b, _ := s.Bounds("g/b")
	if a.X+a.W != b.X || a.Y != b.Y || a.H != b.H {
		t.Fatal(a, b)
	}
	s.Focus("g/a")
	for _, step := range []struct{ key, id string }{{"Right", "g/c"}, {"Enter", "g/c"}, {"Tab", "a/one/trigger"}, {"Down", "a/three/trigger"}, {"Home", "a/one/trigger"}} {
		if err := s.Key(KeyEvent{Key: step.key}); err != nil {
			t.Fatal(err)
		}
		mount(t, s, view())
		if s.Focused() != step.id {
			t.Fatalf("%s focus %s, want %s", step.key, s.Focused(), step.id)
		}
	}
	if calls != 1 {
		t.Fatal("arrow keys activated a toggle")
	}
}

func TestRTLSliderAndProgress(t *testing.T) {
	s := surface(t)
	v := .25
	var progress, thumb Rect
	capture := func(_ *Painter, a SurfaceAppearance) bool {
		if a.Kind == ProgressKind && a.Part == SurfaceValue {
			progress = a.Bounds
		}
		if a.Kind == SliderKind && a.Part == SurfaceThumb {
			thumb = a.Bounds
		}
		return false
	}
	mount(t, s, Direction("root", RightToLeft, Slider("s", "Level", v, 0, 1, .25, func(n float64) { v = n }).Width(220), Progress("p", "Done", v).Width(220)).WithSurfacePainter(capture, true))
	if _, err := s.Render(); err != nil {
		t.Fatal(err)
	}
	if progress.X != 165 || progress.W != 55 || thumb.X+thumb.W/2 != 160 {
		t.Fatal(progress, thumb)
	}
	s.Focus("s")
	if err := s.Key(KeyEvent{Key: "Left"}); err != nil {
		t.Fatal(err)
	}
	if v != .5 {
		t.Fatal(v)
	}
	for _, kind := range []string{"down", "up"} {
		if err := s.Pointer(PointerEvent{Kind: kind, X: 10, Y: 10}); err != nil {
			t.Fatal(err)
		}
	}
	if v != 1 {
		t.Fatal(v)
	}
}

func TestOTPGeometryAndNativeHitTesting(t *testing.T) {
	s := surface(t)
	mount(t, s, Column("outer", InputOTP("otp", "Code", NewTextBuffer("123456"), 6).Width(211)).Padding(13))
	s.Focus("otp")
	r, _ := s.Bounds("otp")
	pitch, gap := otpGeometry(r, 6)
	if pitch*6-gap != r.W {
		t.Fatal("trailing gap")
	}
	for i := range 6 {
		cell, ok := s.NativeTextRect(i)
		if !ok || cell.X != r.X+float64(i)*pitch {
			t.Fatal("wrong native position", cell)
		}
		if index, ok := s.NativeTextIndex(cell.X+(pitch-gap)/2, cell.Y); !ok || index != i {
			t.Fatal(i, index)
		}
	}
}

func TestDataTableStableOrderAndSnapshot(t *testing.T) {
	s := surface(t)
	state := NewDataTableState(2)
	state.SortColumn = "name"
	state.Descending = true
	source := []DataRow{{"first", map[string]string{"name": "Bravo"}}, {"second", map[string]string{"name": "BRAVO"}}, {"third", map[string]string{"name": "Alpha"}}}
	view := DataTable("grid", state, []TableColumn{{ID: "name", Width: 160, Sortable: true}}, source)
	source[0].Cells["name"] = "changed"
	source[0].Key = "changed"
	mount(t, s, view)
	a, _ := s.Bounds("grid/row/first")
	b, _ := s.Bounds("grid/row/second")
	if a.Y >= b.Y || s.entries[s.index["grid/cell/first/name"]].element.text != "Bravo" {
		t.Fatal("unstable order or live source")
	}
	click(t, s, "grid/select-page")
	if !state.Selected["first"] || !state.Selected["second"] || len(state.Selected) != 2 {
		t.Fatal(state.Selected)
	}
}
