package glass_test

import (
	"image"
	"image/color"
	"math"
	"strconv"
	"testing"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/baseui/glass"
)

func TestGlassPaintIsOptInAndTranslucent(t *testing.T) {
	for _, dark := range []bool{false, true} {
		theme := ui.NewTheme(dark)
		s, err := ui.NewSurface(300, 120, theme)
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		render := func(backdrop color.NRGBA, styled bool) *image.RGBA {
			t.Helper()
			button := ui.Button("button", "", nil).Variant(ui.Outline).CornerRadius(32)
			if styled {
				button = glass.Button("button", "", nil)
			}
			root := ui.Column("root", button.Height(40),
				ui.Button("plain", "", nil).Width(100).Height(36),
			).Padding(8).PaintSurface(func(p *ui.Painter, r ui.Rect) { p.Fill(r, backdrop, 0) })
			if err := s.Mount(root); err != nil {
				t.Fatal(err)
			}
			img, err := s.RenderScaled(2, nil)
			if err != nil {
				t.Fatal(err)
			}
			return img
		}
		blue := color.NRGBA{B: 200, A: 255}
		pink := color.NRGBA{R: 230, B: 180, A: 255}
		standard, cool, warm := render(blue, false), render(blue, true), render(pink, true)
		if cool.RGBAAt(120, 52) == standard.RGBAAt(120, 52) || cool.RGBAAt(120, 52) == warm.RGBAAt(120, 52) {
			t.Fatalf("dark=%v: glass surface did not differ from default paint or respond to its backdrop", dark)
		}
		if cool.RGBAAt(120, 16) == cool.RGBAAt(120, 35) || cool.RGBAAt(120, 35) != cool.RGBAAt(120, 78) {
			t.Fatalf("dark=%v: expected a fine border around a uniform glass fill", dark)
		}
		if cool.RGBAAt(80, 134) != standard.RGBAAt(80, 134) {
			t.Fatalf("dark=%v: glass paint changed the adjacent standard control", dark)
		}
	}
}

func TestGlassUsesNativeInteractionModel(t *testing.T) {
	s, err := ui.NewSurface(480, 480, ui.NewTheme(false))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var switched bool
	slider := 20.
	chosen := "one"
	buffer := ui.NewTextBuffer("")
	selectState := &ui.SelectState{Value: "one"}
	options := []ui.Option{{ID: "one", Label: "One"}, {ID: "two", Label: "Two"}}
	mount := func() {
		t.Helper()
		err := s.Mount(glass.Panel("panel",
			glass.Switch("switch", "Switch", switched, func(v bool) { switched = v }),
			glass.Slider("slider", "Slider", slider, 0, 100, 5, func(v float64) { slider = v }),
			glass.SegmentedControl("segment", "Segment", chosen, options, func(v string) { chosen = v }),
			glass.Select("select", "Select", selectState, options),
			glass.Input("input", "Input", buffer),
			glass.Button("disabled", "Disabled", func() { t.Error("disabled action invoked") }).Disabled(true),
			glass.Button("readonly", "Read only", func() { t.Error("read-only action invoked") }).ReadOnly(true),
		))
		if err != nil {
			t.Fatal(err)
		}
	}
	key := func(id, key string) {
		t.Helper()
		if !s.Focus(id) {
			t.Fatalf("could not focus %q", id)
		}
		if err := s.Key(ui.KeyEvent{Key: key}); err != nil {
			t.Fatal(err)
		}
	}
	click := func(id string) {
		t.Helper()
		r, ok := s.Bounds(id)
		if !ok {
			t.Fatalf("missing bounds for %q", id)
		}
		for _, kind := range []string{"down", "up"} {
			if err := s.Pointer(ui.PointerEvent{Kind: kind, X: r.X + r.W/2, Y: r.Y + r.H/2}); err != nil {
				t.Fatal(err)
			}
		}
	}
	mount()
	click("switch")
	key("slider", "Right")
	key("segment/one", "Right")
	if !switched || slider != 25 || chosen != "two" {
		t.Fatalf("unexpected state: switch=%v slider=%v segment=%q", switched, slider, chosen)
	}
	key("select/trigger", "Down")
	mount()
	key("select/option/two", "Enter")
	mount()
	if selectState.Open || selectState.Value != "two" || s.Focused() != "select/trigger" {
		t.Fatalf("select state=%+v, focus=%q", selectState, s.Focused())
	}

	key("input", "End")
	s.SetComposition("你好")
	if err := s.CommitComposition(); err != nil {
		t.Fatal(err)
	}
	if buffer.String() != "你好" {
		t.Fatalf("composition did not commit: %q", buffer.String())
	}
	click("disabled")
	click("readonly")
	roles := map[string]string{}
	for _, node := range s.Accessibility() {
		roles[node.ID] = node.Role
	}
	for id, role := range map[string]string{"slider": "slider", "switch": "switch", "input": "textbox", "select/trigger": "combobox", "segment/two": "tab"} {
		if roles[id] != role {
			t.Errorf("accessibility role for %q: got %q, want %q", id, roles[id], role)
		}
	}
}

func TestPanelMaterialControlsBackdropDetail(t *testing.T) {
	s, err := ui.NewSurface(96, 72, ui.NewTheme(false))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	contrast := func(material glass.Material) int {
		t.Helper()
		root := ui.Column("root", glass.PanelWithMaterial("panel", material).Height(60)).PaintSurface(func(p *ui.Painter, r ui.Rect) {
			for x := 0.; x < r.W; x += 2 {
				p.Fill(ui.Rect{X: x, Y: r.Y, W: 1, H: r.H}, color.NRGBA{A: 255}, 0)
			}
		})
		if err := s.Mount(root); err != nil {
			t.Fatal(err)
		}
		img, err := s.Render()
		if err != nil {
			t.Fatal(err)
		}
		return int(img.RGBAAt(45, 30).R) - int(img.RGBAAt(44, 30).R)
	}
	clear, frost, opaque := contrast(glass.Clear), contrast(glass.Regular), contrast(glass.Opaque)
	if clear < 100 || frost >= clear/3 || opaque != 0 {
		t.Fatalf("backdrop contrast: clear=%d regular=%d opaque=%d", clear, frost, opaque)
	}
}

func TestStepperValueCenteredBetweenActions(t *testing.T) {
	for _, value := range []float64{6, 12, -2.5} {
		s, err := ui.NewSurface(190, 100, ui.NewTheme(false))
		if err != nil {
			t.Fatal(err)
		}
		if err = s.Mount(ui.Column("root", glass.Stepper("step", "Sessions", value, -10, 20, .5, nil).Width(145)).Padding(8)); err != nil {
			t.Fatal(err)
		}
		left, _ := s.Bounds("step/decrease")
		right, _ := s.Bounds("step/increase")
		cell, _ := s.Bounds("step/value")
		if left.W != right.W || left.H != left.W || left.Y != right.Y || cell.Y != left.Y || cell.H != left.H {
			t.Fatalf("unaligned stepper: %v %v %v", left, cell, right)
		}
		for _, scale := range []float64{1, 1.25, 2} {
			img, err := s.RenderScaled(scale, nil)
			if err != nil {
				t.Fatal(err)
			}
			ink := image.Rectangle{}
			for y := int(cell.Y * scale); y < int((cell.Y+cell.H)*scale); y++ {
				for x := int(cell.X * scale); x < int((cell.X+cell.W)*scale); x++ {
					if img.RGBAAt(x, y).R < 100 {
						ink = ink.Union(image.Rect(x, y, x+1, y+1))
					}
				}
			}
			cx := (left.X + left.W + right.X) * scale / 2
			cy := (left.Y + left.H/2) * scale
			if ink.Empty() || math.Abs(float64(ink.Min.X+ink.Max.X)/2-cx) > 1.5*scale || math.Abs(float64(ink.Min.Y+ink.Max.Y)/2-cy) > 2*scale {
				t.Fatalf("value %g scale %g ink %v expected center %.2f,%.2f", value, scale, ink, cx, cy)
			}
		}
		s.Close()
	}
}

func TestTokenChipAlignsLabelAndRemoveAction(t *testing.T) {
	tokens := []string{"急急急", "A much longer tag for a narrow field", "Go"}
	for _, dark := range []bool{false, true} {
		s, err := ui.NewSurface(160, 240, ui.NewTheme(dark))
		if err != nil {
			t.Fatal(err)
		}
		state := &ui.TokenFieldState{Tokens: append([]string(nil), tokens...)}
		view := func() *ui.Element { return glass.TokenField("tags", "Tags", state, ui.TokenFieldOptions{}).Width(130) }
		if err := s.Mount(view()); err != nil {
			t.Fatal(err)
		}
		for i := range tokens {
			id := strconv.Itoa(i)
			chip, _ := s.Bounds("tags/token/" + id)
			label, _ := s.Bounds("tags/value/" + id)
			action, _ := s.Bounds("tags/remove/" + id)
			if label.W <= 0 || label.Y+label.H/2 != action.Y+action.H/2 || action.Y+action.H/2 != chip.Y+chip.H/2 || label.X+label.W > action.X || action.X+action.W > chip.X+chip.W || chip.W > 130 || action.W != 24 {
				t.Fatalf("chip=%v label=%v action=%v", chip, label, action)
			}
		}
		for _, scale := range []float64{1, 1.25, 2} {
			if _, err := s.RenderScaled(scale, nil); err != nil {
				t.Fatal(err)
			}
		}
		if !s.Focus("tags/remove/1") {
			t.Fatal("cannot focus removal")
		}
		if err := s.Key(ui.KeyEvent{Key: "Enter"}); err != nil {
			t.Fatal(err)
		}
		if len(state.Tokens) != 2 || state.Tokens[0] != tokens[0] || state.Tokens[1] != tokens[2] {
			t.Fatal(state.Tokens)
		}
		s.Close()
	}
}
