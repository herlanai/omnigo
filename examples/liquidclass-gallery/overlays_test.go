package main

import (
	"testing"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	lc "github.com/herlanai/omnigo/omniui/plugins/liquidclass"
)

// Closed overlays hide their child IDs and dimensions. Exercise the actual
// demo triggers as well as the catalog's default, closed presentation.
func TestOverlayGalleryTriggers(t *testing.T) {
	for _, name := range []string{"Dialog", "AlertDialog", "Drawer", "Sheet", "Command", "Popover", "Popup", "Menu", "DropdownMenu", "ContextMenu"} {
		t.Run(name, func(t *testing.T) {
			s, err := ui.NewSurface(720, 560, lc.Theme(false))
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			var demo overlayDemo
			mount := func() {
				t.Helper()
				if err := s.Mount(stage(demo.view(name))); err != nil {
					t.Fatal(err)
				}
			}
			mount()
			id := "ov/" + name
			trigger, panel := id+"/trigger", id
			key := ui.KeyEvent{Key: "Enter"}
			switch name {
			case "Menu", "Popup":
				panel += "/popup"
			case "ContextMenu", "DropdownMenu":
				panel += "/popup"
				trigger = id + "/anchor"
				if name == "ContextMenu" {
					key = ui.KeyEvent{Key: "F10", Shift: true}
				}
			}
			if !s.Focus(trigger) {
				t.Fatalf("missing trigger %q", trigger)
			}
			if err := s.Key(key); err != nil {
				t.Fatal(err)
			}
			mount()
			if r, ok := s.VisibleBounds(panel); !ok || r.W <= 0 || r.H <= 0 {
				t.Fatalf("%s did not open, got %+v", panel, r)
			}
			if err := s.Key(ui.KeyEvent{Key: "Escape"}); err != nil {
				t.Fatal(err)
			}
			mount()
			if _, ok := s.Bounds(panel); ok || s.Focused() != trigger {
				t.Fatalf("%s failed to restore trigger focus, got %q", panel, s.Focused())
			}
		})
	}
}
