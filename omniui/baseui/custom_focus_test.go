package baseui

import (
	"bytes"
	"image/color"
	"testing"
)

func TestCustomFocusCuePreservesInputWithoutOuterRing(t *testing.T) {
	s := surface(t)
	focusSeen := false
	typed := ""
	canvas := Canvas("terminal", "Terminal", func(p *Painter, r Rect) {
		focusSeen = p.Focused()
		p.Fill(r, color.NRGBA{R: 255, G: 255, B: 255, A: 255}, 0)
	}).Width(200).Height(100).FocusRing(false).InputMethod(NewTextBuffer(""), Rect{H: 20}).OnTextInput(func(v string) { typed += v })
	mount(t, s, Column("root", canvas).Padding(12))
	before, err := s.Render()
	if err != nil {
		t.Fatal(err)
	}
	if !s.Focus("terminal") {
		t.Fatal("custom focus disabled keyboard focus")
	}
	after, err := s.Render()
	if err != nil {
		t.Fatal(err)
	}
	if !focusSeen || !bytes.Equal(before.Pix, after.Pix) {
		t.Fatal("custom focus added framework outline or lost focus state")
	}
	if err := s.TextInput("中文 input"); err != nil {
		t.Fatal(err)
	}
	if typed != "中文 input" {
		t.Fatal("input lost", typed)
	}
	s.SetActive(false)
	s.Render()
	if focusSeen || s.Focused() != "terminal" {
		t.Fatal("inactive cursor should lose active focus without clearing keyboard target")
	}
	s.SetActive(true)
	s.Render()
	if !focusSeen {
		t.Fatal("focus did not return")
	}
	mount(t, s, Button("button", "Normal", nil).Width(100))
	plain, _ := s.Render()
	s.Focus("button")
	outlined, _ := s.Render()
	if bytes.Equal(plain.Pix, outlined.Pix) {
		t.Fatal("normal buttons lost keyboard outline")
	}
}

func TestPainterClippedDoesNotBleedAcrossCells(t *testing.T) {
	for _, scale := range []float64{1, 1.5, 2} {
		s := surface(t)
		mount(t, s, Canvas("cells", "Cells", func(p *Painter, r Rect) {
			p.Fill(r, color.NRGBA{R: 255, G: 255, B: 255, A: 255}, 0)
			p.Clipped(Rect{X: 10, Y: 10, W: 10, H: 20}).Fill(Rect{W: 200, H: 100}, color.NRGBA{R: 255, A: 255}, 0)
		}).Width(200).Height(100))
		img, err := s.RenderScaled(scale, nil)
		if err != nil {
			t.Fatal(err)
		}
		inside := img.RGBAAt(int(15*scale), int(15*scale))
		outside := img.RGBAAt(int(25*scale), int(15*scale))
		if inside.G != 0 || outside.G != 255 {
			t.Fatalf("scale %v clipped cell bleed: %v %v", scale, inside, outside)
		}
		s.Close()
	}
}

func TestCompositeBlankAreaForwardsFocusToInput(t *testing.T) {
	s := surface(t)
	typed := ""
	view := func(disabled bool) *Element {
		canvas := Canvas("input", "Input", func(*Painter, Rect) {}).Height(40).InputMethod(NewTextBuffer(""), Rect{H: 20}).OnTextInput(func(text string) { typed += text }).Disabled(disabled)
		return Column("root", ScrollArea("viewport", &ScrollState{}, canvas).Height(200).FocusTarget("input"), Button("next", "Next", nil))
	}
	mount(t, s, view(false))
	s.Pointer(PointerEvent{Kind: "down", X: 30, Y: 150})
	s.Pointer(PointerEvent{Kind: "up", X: 30, Y: 150})
	if s.Focused() != "input" {
		t.Fatal("blank viewport stole input focus", s.Focused())
	}
	s.TextInput("shell")
	if typed != "shell" {
		t.Fatal("input did not reach canvas")
	}
	s.Key(KeyEvent{Key: "Tab"})
	if s.Focused() != "next" {
		t.Fatal("container added duplicate tab stop", s.Focused())
	}
	mount(t, s, view(true))
	s.Pointer(PointerEvent{Kind: "down", X: 30, Y: 150})
	if s.Focused() == "input" {
		t.Fatal("disabled descendant received redirected focus")
	}
}
