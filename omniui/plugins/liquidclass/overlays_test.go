package liquidclass_test

import (
	"testing"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	lc "github.com/herlanai/omnigo/omniui/plugins/liquidclass"
)

type overlayScene struct {
	*ui.Surface
	t *testing.T
}

func newOverlayScene(t *testing.T, dark bool) *overlayScene {
	t.Helper()
	s, err := ui.NewSurface(760, 540, lc.Theme(dark))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return &overlayScene{s, t}
}

func (s *overlayScene) check(err error) {
	s.t.Helper()
	if err != nil {
		s.t.Fatal(err)
	}
}

func (s *overlayScene) mount(elements ...*ui.Element) {
	s.t.Helper()
	s.check(s.Mount(ui.Column("root", elements...).Padding(28).Gap(12)))
}

func (s *overlayScene) render() {
	s.t.Helper()
	_, err := s.RenderScaled(1.25, nil)
	s.check(err)
}

func (s *overlayScene) key(id, key string) {
	s.t.Helper()
	if !s.Focus(id) {
		s.t.Fatalf("cannot focus %q", id)
	}
	s.check(s.Key(ui.KeyEvent{Key: key}))
}

func (s *overlayScene) box(id string) ui.Rect {
	s.t.Helper()
	r, ok := s.Bounds(id)
	if !ok || r.W <= 0 || r.H <= 0 {
		s.t.Fatalf("missing bounds of %q, got %+v", id, r)
	}
	return r
}

func TestFrostedModalGeometryAndKeyboard(t *testing.T) {
	for _, dark := range []bool{false, true} {
		s := newOverlayScene(t, dark)
		open := false
		close := func() { open = false }
		var cmd ui.CommandState
		calls := 0
		mount := func() {
			s.mount(lc.Button("launch", "Open", func() { open = true }),
				lc.Dialog("panel", "Choose", open, close, lc.Command("find", &cmd, []ui.CommandItem{
					{ID: "blocked", Label: "Disabled", Disabled: true, Action: func() { t.Fatal("disabled command ran") }},
					{ID: "first", Label: "First"},
					{ID: "last", Label: "Last", Action: func() { calls++; close() }},
				})).AutoFocus("find/query"))
		}
		mount()
		s.key("launch", "Enter")
		mount()
		s.check(s.Advance(400 * time.Millisecond))
		s.render()
		if !open || s.Focused() != "find/query" || s.Focus("launch") || s.box("panel").W != 420 {
			t.Fatal("palette lost focus isolation or width", s.Focused())
		}
		panel, dismiss := s.box("panel"), s.box("panel/close")
		if dismiss.W != 34 || dismiss.H != 34 || dismiss.X+dismiss.W != panel.X+panel.W-24 || dismiss.Y != panel.Y+24 {
			t.Fatal("dialog dismiss button lost its inset or size", dismiss, panel)
		}
		s.SetComposition("A")
		s.check(s.Key(ui.KeyEvent{Key: "Escape"}))
		if !open || cmd.Query.Composition() != "" {
			t.Fatal("first Escape must cancel preedit only")
		}
		s.check(s.Key(ui.KeyEvent{Key: "Down"}))
		mount()
		s.check(s.Key(ui.KeyEvent{Key: "Enter"}))
		mount()
		if calls != 1 || open || s.Focused() != "launch" {
			t.Fatal("command did not restore focus", calls, s.Focused())
		}
		open = true
		s.mount(lc.AlertDialog("alert", "Discard?", "Cancel keeps the changes", true, close, nil))
		s.check(s.Pointer(ui.PointerEvent{Kind: "down", X: 1, Y: 1}))
		if !open || s.Focused() != "alert/cancel" {
			t.Fatal("alert backdrop did not guard confirmation")
		}
		s.mount(lc.Sheet("side", "Display", true, ui.Right, close))
		if r := s.box("side"); r.X != 330 || r.Y != 10 || r.H != 520 {
			t.Fatal("sheet insets", r)
		}
		drawer := ui.DrawerState{Open: true}
		s.mount(lc.Drawer("drawer", "Theme", &drawer, close, lc.Button("item", "Choose", close)))
		if r := s.box("drawer"); r.W != 640 || r.X != 60 || r.Y+r.H != 530 {
			t.Fatal("drawer insets", r)
		}
		if s.Focused() != "drawer/close" {
			t.Fatal("drawer should focus the close button before its full-width drag handle", s.Focused())
		}
		s.key("drawer/handle", "Down")
		if open || drawer.Open {
			t.Fatal("drawer handle did not close")
		}
	}
}

func TestFrostedPopupAndPassiveHints(t *testing.T) {
	s := newOverlayScene(t, false)
	open := false
	mount := func() {
		s.mount(lc.Popup("display", "Display", open, func(v bool) { open = v }, lc.Button("inside", "Apply", nil)).Width(308))
	}
	mount()
	s.key("display/trigger", "Down")
	mount()
	s.check(s.Advance(450 * time.Millisecond))
	s.render()
	r, p := s.box("display/trigger"), s.box("display/popup")
	if p.Y != r.Y+r.H+8 || p.X+p.W/2 != r.X+r.W/2 || p.W < 170 {
		t.Fatal("centered popup geometry", r, p)
	}
	s.key("inside", "Escape")
	mount()
	if open || s.Focused() != "display/trigger" {
		t.Fatal("popup focus return", s.Focused())
	}

	s.mount(lc.Button("target", "Show tip", nil).Width(150),
		lc.Tooltip("tip", "target", "More options"),
		lc.Button("second", "Profile", nil).Width(150),
		lc.HoverCard("preview", "second", lc.Button("inspect", "Inspect", nil)))
	s.check(s.Pointer(ui.PointerEvent{Kind: "move", X: 60, Y: 40}))
	s.box("tip")
	s.render()
	s.check(s.Key(ui.KeyEvent{Key: "Escape"}))
	if _, ok := s.Bounds("tip"); ok {
		t.Fatal("tooltip survived dismiss")
	}
	s.key("second", "Home")
	s.box("preview")
	s.key("inspect", "Escape")
	if s.Focused() != "second" {
		t.Fatal("hover card focus return")
	}
}

func TestFrostedMenusAndToast(t *testing.T) {
	s := newOverlayScene(t, true)
	var menu ui.MenuState
	var context ui.ContextMenuState
	actions := 0
	items := []ui.MenuItem{{ID: "skip", Label: "Disabled", Disabled: true}, {ID: "add", Label: "Add", Action: func() { actions++ }}}
	mount := func() {
		s.mount(lc.Menu("menu", "Actions", &menu, items),
			lc.ContextMenu("context", lc.Button("file", "File", nil), &context, items))
	}
	mount()
	s.key("menu/trigger", "Down")
	mount()
	s.render()
	if s.Focused() != "menu/item/add" {
		t.Fatal("did not skip disabled row", s.Focused())
	}
	s.check(s.Key(ui.KeyEvent{Key: "Enter"}))
	mount()
	s.key("file", "Home")
	s.check(s.Key(ui.KeyEvent{Key: "F10", Shift: true}))
	mount()
	s.check(s.Key(ui.KeyEvent{Key: "Enter"}))
	mount()
	if actions != 2 || s.Focused() != "file" {
		t.Fatal("menu action or focus", actions, s.Focused())
	}

	var notices lc.ToasterState
	notices.Add(ui.ToastOptions{Title: "Timed", Duration: time.Second})
	s.mount(lc.Toast("inline", ui.ToastOptions{Title: "Saved", ActionLabel: "Undo", Action: func() { actions-- }}, nil),
		lc.Toaster("notices", &notices))
	if box, dismiss := s.box("inline"), s.box("inline/dismiss"); box.H != 54 || dismiss.W != 34 || dismiss.X+dismiss.W != box.X+box.W-12 {
		t.Fatal("single-line toast dimensions", box, dismiss)
	}
	s.key("inline/action", "Enter")
	s.check(s.Advance(800 * time.Millisecond))
	s.render()
	s.SetActive(false)
	s.check(s.Advance(2 * time.Second))
	s.SetActive(true)
	if notices.Count() != 1 || actions != 1 {
		t.Fatal("timed notification or undo", notices.Count(), actions)
	}
	s.check(s.Advance(2200 * time.Millisecond))
	if notices.Count() != 0 {
		t.Fatal("notification missed its deadline")
	}
}
