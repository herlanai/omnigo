//go:build (windows || (linux && !android) || (darwin && !ios)) && (amd64 || arm64)

package host

import (
	"image"
	"strings"
	"testing"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

func newAccessFixture(t *testing.T) *desktopAccess {
	t.Helper()
	s, err := ui.NewSurface(480, 320, ui.NewTheme(false))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	w := &softwareWindow{surface: s, ctx: t.Context(), dpi: 120, content: ContentWindowOptions{Title: "Window", Width: 600, Height: 400}}
	a := newDesktopAccess(w)
	t.Cleanup(a.detach)
	return a
}

func TestDesktopAccessIdentityAndGeometry(t *testing.T) {
	a := newAccessFixture(t)
	updates := 0
	a.notify = func(_, _ *desktopTree) { updates++ }
	button := func() *ui.Element { return ui.Button("action", "Go", func() {}).Disabled(true) }
	mount := func(child *ui.Element) *desktopTree {
		t.Helper()
		if err := a.window.surface.Mount(ui.Column("root", child).Padding(16)); err != nil {
			t.Fatal(err)
		}
		a.snapshot()
		return a.current.Load()
	}
	first := mount(button())
	key := first.byID["action"]
	node := first.node(key)
	if node == nil || !node.Disabled || node.rect.Min != image.Pt(20, 20) || node.rect.Empty() {
		t.Fatalf("invalid button snapshot: %+v", node)
	}
	if first.hit(node.rect.Min, accessRoot) != key || first.hit(image.Pt(600, 400), accessRoot) != 0 {
		t.Fatal("invalid scaled hit test")
	}
	a.snapshot()
	if mount(button()) != first || updates != 1 {
		t.Fatal("identical frame replaced its snapshot")
	}
	a.origin = image.Pt(-150, 80)
	a.snapshot()
	moved := a.current.Load()
	if moved == first || moved.node(key) == nil || moved.origin != a.origin || first.origin != image.Pt(0, 0) {
		t.Fatal("screen origin or stable identity lost")
	}
	a.window.dpi = 192
	a.snapshot()
	if n := a.current.Load().node(key); n == nil || n.rect.Min != image.Pt(32, 32) {
		t.Fatal("DPI change lost")
	}
	if mount(ui.Text("other", "Empty")).node(key) != nil {
		t.Fatal("stale node still visible")
	}
	next := mount(button())
	if next.byID["action"] <= key || next.node(key) != nil {
		t.Fatal("removed identity incorrectly reused")
	}
	a.detach()
	a.snapshot()
	if a.current.Load() != nil || a.window != nil || a.scratch != nil {
		t.Fatal("detached tree retained state")
	}
}

func TestDesktopAccessTextSelectionAndPrivacy(t *testing.T) {
	a := newAccessFixture(t)
	buffer := ui.NewTextBuffer("甲🌛乙")
	secret := ui.NewTextBuffer("private")
	if err := a.window.surface.Mount(ui.Column("root",
		ui.Input("editor", "Notes", buffer),
		ui.Input("private", "Password", secret).Password(true),
		ui.Input("read", "Locked", ui.NewTextBuffer("Text")).ReadOnly(true),
	)); err != nil {
		t.Fatal(err)
	}
	a.snapshot()
	before := a.current.Load()
	a.snapshot()
	if a.current.Load() != before {
		t.Fatal("unchanged text caused snapshot churn")
	}
	hidden := before.node(before.byID["private"])
	if hidden == nil || hidden.text == nil || strings.Contains(hidden.Value, "private") || strings.Contains(hidden.text.Text, "private") {
		t.Fatal("password exposed")
	}
	locked := before.node(before.byID["read"])
	if locked == nil || !locked.ReadOnly || locked.text == nil || locked.text.Editable {
		t.Fatal("read-only state lost")
	}
	key := before.byID["editor"]
	buffer.Select(1, 2)
	a.snapshot()
	after := a.current.Load()
	n := after.node(key)
	if after == before || n == nil || n.text == nil || n.text.Selected != (ui.TextRange{Location: 1, Length: 2}) {
		t.Fatal("UTF-16 selection change lost")
	}
	buffer.Set("updated")
	a.snapshot()
	if n.text.Text != "甲🌛乙" || a.current.Load().node(key).text.Text != "updated" {
		t.Fatal("mutable buffer invalidated immutable snapshot")
	}
}
