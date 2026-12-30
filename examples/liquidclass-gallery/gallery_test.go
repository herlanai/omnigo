package main

import (
	"testing"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	lc "github.com/herlanai/omnigo/omniui/plugins/liquidclass"
)

func gallerySurface(t *testing.T, w, h int, dark bool) *ui.Surface {
	t.Helper()
	s, err := ui.NewSurface(w, h, lc.Theme(dark))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	return s
}

func galleryBounds(t *testing.T, s *ui.Surface, id string) ui.Rect {
	t.Helper()
	r, ok := s.VisibleBounds(id)
	if !ok || r.W <= 0 || r.H <= 0 {
		t.Fatalf("missing or clipped %q: %+v", id, r)
	}
	return r
}

// A sample is a different tree from the live window. In particular, modals
// are already open, and tooltips require keyboard focus to become visible.
func TestGalleryCatalogSamples(t *testing.T) {
	if kitCount != 65 || len(catalog) < kitCount+25 {
		t.Fatalf("incomplete catalog: %d kit entries, %d total", kitCount, len(catalog))
	}
	seen := make(map[string]bool)
	for _, item := range catalog {
		if seen[item.name] || item.name == "" || item.label == "" || item.icon == "" {
			t.Fatalf("missing or duplicate entry %+v", item)
		}
		seen[item.name] = true
	}
	for _, dark := range []bool{false, true} {
		window := newGallery()
		window.dark = dark
		live := gallerySurface(t, minWidth, minHeight, dark)
		g := newGallery()
		g.dark = dark
		s := gallerySurface(t, 720, 560, dark)
		for i, item := range catalog {
			// Mount beside the complete navigation tree as well, to detect
			// collisions between IDs in the examples and the desktop shell.
			window.selected = i
			if err := live.Mount(window.view()); err != nil {
				t.Fatalf("window %s (dark=%v): %v", item.name, dark, err)
			}
			galleryBounds(t, live, "example")
			if err := s.Mount(g.sample(item)); err != nil {
				t.Fatalf("mount %s (dark=%v): %v", item.name, dark, err)
			}
			if item.name == "Tooltip" || item.name == "HoverCard" {
				if !s.Focus("ov/" + item.name + "/anchor") {
					t.Fatalf("%s anchor is not focusable", item.name)
				}
			}
			if err := s.Advance(time.Duration(i+1) * time.Second); err != nil {
				t.Fatal(err)
			}
			if title, ok := s.AccessibilityByID("name"); !ok || title.Value != item.name {
				t.Fatalf("%s rendered under wrong title %q", item.name, title.Value)
			}
			root := g.demo(item.name).ID()
			galleryBounds(t, s, root)
			switch item.name {
			case "Dialog", "Command", "AlertDialog", "Popover", "Drawer", "Sheet", "Tooltip", "HoverCard":
				galleryBounds(t, s, "ov/"+item.name)
			case "Menu", "ContextMenu", "DropdownMenu", "Popup":
				galleryBounds(t, s, "ov/"+item.name+"/popup")
			}
			// The export command rasterizes the complete set. Keep the normal
			// test run inexpensive, including when run with the race detector.
			switch item.name {
			case "Button", "Dialog", "AreaChart":
				if _, err := s.Render(); err != nil {
					t.Fatalf("paint %s (dark=%v): %v", item.name, dark, err)
				}
			}
		}
	}
}

func TestGalleryNavigationAndTheme(t *testing.T) {
	for _, size := range []struct {
		name string
		w, h int
	}{{"default", width, height}, {"minimum", minWidth, minHeight}} {
		t.Run(size.name, func(t *testing.T) {
			g := newGallery()
			s := gallerySurface(t, size.w, size.h, false)
			check := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			var now time.Duration
			var dark bool
			mount := func() {
				t.Helper()
				now += 40 * time.Millisecond
				check(s.Advance(now))
				if dark != g.dark {
					check(s.SetTheme(lc.Theme(g.dark)))
					dark = g.dark
				}
				check(s.Mount(g.view()))
			}
			click := func(id string) {
				t.Helper()
				r := galleryBounds(t, s, id)
				for _, kind := range []string{"down", "up"} {
					check(s.Pointer(ui.PointerEvent{Kind: kind, X: r.X + r.W/2, Y: r.Y + r.H/2}))
				}
				mount()
			}
			detail := func(name string) {
				t.Helper()
				title, ok := s.AccessibilityByID("title")
				if !ok || title.Value != name || g.selected < 0 || catalog[g.selected].name != name {
					t.Fatalf("expected %s, got %q at %d", name, title.Value, g.selected)
				}
				galleryBounds(t, s, "example")
			}
			mount()
			for _, item := range catalog[:9] {
				galleryBounds(t, s, "tile/"+item.name+"/open")
			}
			click("demo/Button")
			click("tile/Button/open")
			detail("Button")
			click("go/arrow-left")
			detail(catalog[len(catalog)-1].name)
			click("go/arrow-right")
			detail("Button")
			click("background")
			click("mode")
			if !g.dark || !g.aurora || !g.controls.added {
				t.Fatal("appearance change lost state or did not apply")
			}
			if size.w == minWidth {
				img, err := s.Render()
				check(err)
				if img.RGBAAt(1, 1).R >= 128 || !g.lastDark || !g.lastAurora {
					t.Fatal("rendered wallpaper did not follow the selected appearance")
				}
			}

			// The toolbar stays put when scrolling and filtering the sidebar.
			bar := galleryBounds(t, s, "bar")
			list := galleryBounds(t, s, "list")
			check(s.Wheel(ui.WheelEvent{X: list.X + 30, Y: list.Y + 32, DeltaY: 320}))
			mount()
			if g.scroll.Y == 0 || galleryBounds(t, s, "bar") != bar {
				t.Fatal("navigation is not scrolling independently")
			}
			click("filter/input")
			s.SetComposition("日期滚轮")
			mount()
			if g.filter.String() != "" || g.filter.Composition() == "" {
				t.Fatal("filter lost or committed the IME draft early")
			}
			check(s.CommitComposition())
			mount()
			if _, ok := s.Bounds("link/Button"); ok || g.scroll.Y != 0 {
				t.Fatal("committed filter retained unrelated rows or stale scroll")
			}
			click("link/DateReel")
			detail("DateReel")
			click("filter/clear")
			click("filter/input")
			check(s.TextInput("nO SuCh ComPoNenT"))
			mount()
			galleryBounds(t, s, "empty")
			check(s.Key(ui.KeyEvent{Key: "Escape"}))
			mount()
			check(s.TextInput("sLiDeR"))
			mount()
			click("link/RangeSlider")
			detail("RangeSlider")
			click("go/arrow-right")
			detail("PasswordInput")
			if g.filter.String() != "" {
				t.Fatal("next-control navigation left a stale filter")
			}
			click("home")
			galleryBounds(t, s, "overview")
			if g.selected != -1 || g.scroll.Y != 0 || !g.controls.added {
				t.Fatal("home navigation lost state or failed to reset the sidebar")
			}
		})
	}
}

func TestOverviewPages(t *testing.T) {
	s := gallerySurface(t, minWidth, minHeight, false)
	g := newGallery()
	seen := map[string]bool{}
	for page := range pageCount() {
		if err := s.Mount(g.view()); err != nil {
			t.Fatalf("page %d: %v", page, err)
		}
		if g.page != page {
			t.Fatalf("page %d, expected %d", g.page, page)
		}
		for _, item := range catalog {
			id := "tile/" + item.name
			r, ok := s.Bounds(id)
			if !ok {
				continue
			}
			body, ok := s.Bounds(id + "/body")
			if !ok || r.W <= 0 || body.H <= 0 || seen[id] {
				t.Fatalf("duplicate or clipped %s %v", id, body)
			}
			seen[id] = true
		}
		if !s.Focus("overview/arrow-right") {
			t.Fatal("next page missing")
		}
		if err := s.Key(ui.KeyEvent{Key: "Enter"}); err != nil {
			t.Fatal(err)
		}
	}
	if g.page != 0 || len(seen) != len(catalog) {
		t.Fatalf("wrap=%d, entries=%d", g.page, len(seen))
	}
}
