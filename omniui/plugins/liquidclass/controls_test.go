package liquidclass_test

import (
	"bytes"
	"image"
	"image/color"
	"testing"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/icon/lucide"
	lc "github.com/herlanai/omnigo/omniui/plugins/liquidclass"
)

func TestFrostedTransmissionAndPrism(t *testing.T) {
	for _, dark := range []bool{false, true} {
		s := newOverlayScene(t, dark)
		render := func() *image.RGBA {
			im, err := s.Render()
			s.check(err)
			return im
		}
		backdrop := color.NRGBA{R: 255, A: 255}
		s.mount(ui.Column("scene",
			lc.Card("frost").Height(110),
			lc.PanelWithMaterial("opaque", lc.Opaque).Height(110),
			lc.Button("action", "Add", nil).Width(190),
			lc.Button("neutral", "Add", nil).Variant(ui.Secondary).Width(190),
		).Padding(20).Gap(12).PaintSurface(func(p *ui.Painter, r ui.Rect) { p.Fill(r, backdrop, 0) }))
		s.check(s.Advance(time.Second))
		first := render()
		if !bytes.Equal(first.Pix, render().Pix) {
			t.Fatal("texture moved on a static frame")
		}
		backdrop = color.NRGBA{B: 255, A: 255}
		second := render()
		sample := func(im *image.RGBA, id string) color.RGBA {
			r := s.box(id)
			return im.RGBAAt(int(r.X+.75*r.W), int(r.Y+.25*r.H))
		}
		frost := sample(first, "frost")
		if frost.R <= sample(second, "frost").R || sample(first, "opaque") != sample(second, "opaque") {
			t.Fatal("frosted and solid surfaces must transmit different amounts of backdrop")
		}
		lit, plain := sample(first, "action"), sample(first, "neutral")
		if int(lit.B)-int(lit.R) < int(plain.B)-int(plain.R)+24 {
			t.Fatalf("lost cool button reflection, got %v vs %v", lit, plain)
		}
	}
}

func TestFrostedNavigation(t *testing.T) {
	for _, direction := range []ui.LayoutDirection{ui.LeftToRight, ui.RightToLeft} {
		for _, group := range []string{"segments", "tabs", "dock", "radio"} {
			s := newOverlayScene(t, false)
			value := "a"
			change := func(v string) { value = v }
			opts := []ui.Option{{ID: "a", Label: "A"}, {ID: "b", Label: "B", Disabled: true}, {ID: "c", Label: "C"}, {ID: "d", Label: "D"}}
			mount := func() {
				var row *ui.Element
				switch group {
				case "segments":
					row = lc.SegmentedControl(group, "Pages", value, opts, change)
				case "tabs":
					row = lc.Tabs(group, "Pages", value, opts, change)
				case "dock":
					var dock []lc.DockItem
					for _, op := range opts {
						dock = append(dock, lc.DockItem{ID: op.ID, Label: op.Label, Icon: lucide.Must("house"), Disabled: op.Disabled})
					}
					row = lc.Dock(group, "Pages", value, dock, change)
				case "radio":
					row = lc.RadioGroup(group, "Pages", value, opts, change)
				}
				s.mount(lc.Direction("layout", direction, row))
			}
			mount()
			if s.Focus(group + "/b") {
				t.Fatal("focus on disabled option")
			}
			next := "Right"
			if direction == ui.RightToLeft {
				next = "Left"
			}
			s.key(group+"/a", next)
			mount()
			if value != "c" || s.Focused() != group+"/c" {
				t.Fatalf("%s direction=%d, selection=%s focus=%s", group, direction, value, s.Focused())
			}
			s.check(s.Advance(80 * time.Millisecond))
			s.check(s.Key(ui.KeyEvent{Key: "End"}))
			mount()
			if value != "d" {
				t.Fatal("End", group, value)
			}
			s.check(s.Key(ui.KeyEvent{Key: next}))
			if value != "a" {
				t.Fatal("wrap", group, value)
			}
		}
	}
}

func TestFrostedSwitchAndRangeDrag(t *testing.T) {
	s := newOverlayScene(t, true)
	checked := false
	var selection ui.RangeSliderState
	selection.High = 100
	mount := func(readOnly bool) {
		s.mount(lc.Switch("toggle", "Lights", checked, func(v bool) { checked = v }).ReadOnly(readOnly),
			lc.Direction("layout", ui.RightToLeft, lc.RangeSlider("range", "Interval", &selection, ui.RangeSliderOptions{Max: 100, Step: 1}).Width(328)),
			lc.Slider("disabled", "Volume", 50, 0, 100, 1, func(float64) { t.Fatal("disabled slider changed") }).Disabled(true))
	}
	send := func(id, kind string, x float64) {
		r := s.box(id)
		s.check(s.Pointer(ui.PointerEvent{Kind: kind, X: r.X + x, Y: r.Y + r.H/2}))
	}
	for _, end := range []string{"cancel", "up"} {
		mount(false)
		send("toggle", "down", 14)
		send("toggle", "move", 39)
		if checked {
			t.Fatal("switch committed before release")
		}
		send("toggle", end, 39)
		if checked != (end == "up") {
			t.Fatal("unexpected switch state after", end)
		}
	}
	mount(true)
	send("toggle", "down", 42)
	send("toggle", "move", 11)
	send("toggle", "up", 11)
	send("disabled", "down", 120)
	send("disabled", "up", 180)
	if !checked {
		t.Fatal("read-only switch changed")
	}
	send("range", "down", 14)
	if selection.Low != 0 {
		t.Fatal("thumb shifted on press", selection)
	}
	send("range", "move", 74)
	if selection.Low != 20 || selection.High != 100 {
		t.Fatal("range hit area", selection)
	}
	mount(false)
	send("range", "cancel", 74)
	if selection.Low != 0 {
		t.Fatal("range lost original endpoint")
	}
	mount(false)
	s.key("range/maximum", "Left")
	mount(false)
	s.key("range/minimum", "End")
	if selection.Low != 99 || selection.High != 99 {
		t.Fatal("keyboard crossed handles", selection)
	}
}

func TestFrostedWorkflowActions(t *testing.T) {
	s := newOverlayScene(t, false)
	decision := ui.ConfirmationPending
	var answers []bool
	var submitted []ui.PromptSubmission
	prompt := ui.PromptInputState{Text: ui.NewTextBuffer("Describe")}
	mount := func() {
		s.mount(lc.Confirmation("review", "Apply", "Check the changes", &decision, func(v bool) { answers = append(answers, v) }),
			lc.PromptInput("ask", &prompt, ui.PromptInputOptions{OnSubmit: func(v ui.PromptSubmission) { submitted = append(submitted, v) }}))
	}
	mount()
	s.key("review/approve", "Enter")
	s.key("review/deny", "Enter")
	mount()
	if len(answers) != 1 || !answers[0] || decision != ui.ConfirmationApproved || s.Focus("review/deny") {
		t.Fatal("replayed decision", answers)
	}
	if !s.Focus("ask/text") {
		t.Fatal("composer not focusable")
	}
	s.SetComposition("磨砂")
	s.check(s.Key(ui.KeyEvent{Key: "Enter"}))
	if len(submitted) != 0 {
		t.Fatal("IME preedit was submitted")
	}
	s.check(s.CommitComposition())
	mount()
	s.check(s.Key(ui.KeyEvent{Key: "Enter"}))
	if len(submitted) != 1 {
		t.Fatal("committed prompt not submitted", submitted)
	}
	s.render()
}

// Sample a text-free slice of the field at both raster scales. A second
// white outline makes the dark top edge brighter than the lower reflection;
// a heavy border erases the soft inset on the light theme.
func TestFrostedFieldEdgeContrast(t *testing.T) {
	for _, dark := range []bool{true, false} {
		s := newOverlayScene(t, dark)
		s.mount(lc.SearchInput("search", "Search", ui.NewTextBuffer("")).Width(270).Height(50))
		r := s.box("search")
		for _, scale := range []float64{1, 2} {
			im, err := s.RenderScaled(scale, nil)
			s.check(err)
			sample := func(x, y float64) int { return int(im.RGBAAt(int((r.X+x)*scale), int((r.Y+y)*scale)).R) }
			top, inset, mid, lower := sample(150, 0), sample(150, 2), sample(150, 25), sample(150, 48)
			if dark {
				if top > mid+70 || sample(0, 25) > mid+110 || inset > mid+18 || lower < mid+30 {
					t.Fatalf("hard or missing reflection at %.1fx: %d %d %d %d", scale, top, inset, mid, lower)
				}
			} else if top < mid-10 || inset >= mid || inset < mid-22 || lower <= inset {
				t.Fatalf("incorrect light inset at %.1fx: %d %d %d %d", scale, top, inset, mid, lower)
			}
		}
	}
}
