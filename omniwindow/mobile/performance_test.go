package mobile

import (
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"testing"
)

func BenchmarkMobileCanvas(b *testing.B) {
	c, err := newCanvas(Options{Create: func() Content {
		return Content{View: func() *ui.Element {
			return ui.Column("root", ui.Text("name", "Hello"), ui.Button("go", "Go", func() {}))
		}}
	}})
	if err != nil {
		b.Fatal(err)
	}
	defer c.close()
	if err = c.resize(390, 844, 2); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := c.render(0); err != nil {
			b.Fatal(err)
		}
	}
}

func TestFrameOwnershipAndBackground(t *testing.T) {
	c, err := newCanvas(Options{Create: func() Content { return Content{View: func() *ui.Element { return ui.Text("msg", "Hi") }} }})
	if err != nil {
		t.Fatal(err)
	}
	defer c.close()
	if err = c.resize(99, 120, 1.25); err != nil {
		t.Fatal(err)
	}
	a, err := c.render(0)
	if err != nil || a.Rect.Dx() != 124 {
		t.Fatal(err)
	}
	b, err := c.render(1)
	if a != b || err != nil {
		t.Fatal("stable viewport reallocated", err)
	}
	if err = c.activate(false); err != nil || c.frame != nil {
		t.Fatal("frame retained in background", err)
	}
	if err = c.activate(true); err != nil {
		t.Fatal(err)
	}
	if err = c.resize(120, 99, 2); err != nil {
		t.Fatal(err)
	}
	b, err = c.render(2)
	if err != nil || a == b || b.Rect.Dx() != 240 {
		t.Fatal("incorrect new target", err)
	}
	c.close()
	if c.frame != nil {
		t.Fatal("retained on close")
	}
}

func TestHardwareInput(t *testing.T) {
	b := ui.NewTextBuffer("")
	c, err := newCanvas(Options{Create: func() Content { return Content{View: func() *ui.Element { return ui.Input("edit", "Name", b) }} }})
	if err != nil {
		t.Fatal(err)
	}
	defer c.close()
	if err = c.resize(320, 446, 2); err != nil || !c.surface.Focus("edit") {
		t.Fatal(err)
	}
	send := func(e ui.KeyEvent, r rune) {
		if err := c.hardwareInput(e, r); err != nil {
			t.Fatal(err)
		}
	}
	for _, r := range "漢é" {
		send(ui.KeyEvent{}, r)
		send(ui.KeyEvent{Up: true}, r)
	}
	send(ui.KeyEvent{Key: "Backspace"}, 0)
	if b.String() != "漢" {
		t.Fatal(b.String())
	}
	if err = c.activate(false); err != nil {
		t.Fatal(err)
	}
	send(ui.KeyEvent{}, 'x')
	if b.String() != "漢" {
		t.Fatal("background input")
	}
}
