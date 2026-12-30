package liquidclass_test

import (
	"bytes"
	"image"
	"image/color"
	"testing"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	lc "github.com/herlanai/omnigo/omniui/plugins/liquidclass"
	"github.com/herlanai/omnigo/omniui/state"
)

func TestFrostedAvatarCropAndCount(t *testing.T) {
	s := newOverlayScene(t, false)
	photo := image.NewRGBA(image.Rect(10, 10, 22, 14))
	for y := 10; y < 14; y++ {
		for x := 14; x < 18; x++ {
			photo.SetRGBA(x, y, color.RGBA{R: 237, G: 122, B: 51, A: 255})
		}
	}
	people := lc.AvatarGroup("group", 1, ui.AvatarMember{Name: "Kai", Image: photo}, ui.AvatarMember{Name: "Mira"}, ui.AvatarMember{Name: "Leo"})
	clear(photo.Pix)
	s.mount(people)
	first, extra := s.box("group/0"), s.box("group/more")
	if extra.X-first.X != 34 || extra.H != 44 {
		t.Fatal("portrait overlap", first, extra)
	}
	if a, ok := s.AccessibilityByID("group/more"); !ok || a.Label != "2 more" {
		t.Fatal("overflow count", a.Label)
	}
	if _, ok := s.Bounds("group/1"); ok {
		t.Fatal("hidden member mounted")
	}
	im, err := s.RenderScaled(1.25, nil)
	s.check(err)
	// The sample is near the left edge of the circle, inside the center crop.
	c := im.RGBAAt(int((first.X+8)*1.25), int((first.Y+22)*1.25))
	if c.R != 237 || c.G != 122 || c.B != 51 {
		t.Fatal("avatar used the original image or stretched its edges", c)
	}
}

func TestDisplayActionsAndReadOnly(t *testing.T) {
	s := newOverlayScene(t, true)
	pages := 1
	state := &ui.CarouselState{}
	var removed, readonly bool
	mount := func() {
		s.mount(lc.Chip("tag", "Archive", func() { removed = true }).ReadOnly(readonly),
			lc.Carousel("cities", "Cities", state, []*ui.Element{ui.Label("tokyo", "Tokyo"), ui.Label("oslo", "Oslo"), ui.Label("lima", "Lima")}).Width(340).ReadOnly(readonly),
			lc.Pagination("pages", pages, 8, func(v int) { pages = v }).ReadOnly(readonly))
	}
	mount()
	if s.Focus("pages/previous") {
		t.Fatal("first page allowed previous")
	}
	s.key("cities/previous", "Enter")
	s.key("pages/page/3", "Enter")
	mount()
	if state.Index != 2 || pages != 3 {
		t.Fatal("selection failed", state.Index, pages)
	}
	if _, ok := s.Bounds("lima"); !ok {
		t.Fatal("wraparound slide missing")
	}
	if _, ok := s.Bounds("pages/page/1"); ok {
		t.Fatal("stale page")
	}
	if a, ok := s.AccessibilityByID("pages/page/3"); !ok || !a.Selected {
		t.Fatal("current page missing")
	}
	readonly = true
	mount()
	s.key("pages/next", "Enter")
	s.key("cities/next", "Enter")
	s.key("tag/remove", "Enter")
	if state.Index != 2 || pages != 3 || removed {
		t.Fatal("read-only actions fired")
	}
	readonly = false
	mount()
	s.key("tag/remove", "Enter")
	if !removed {
		t.Fatal("remove callback did not fire")
	}
	s.render()
}

func TestDisplayScrollAndAccordion(t *testing.T) {
	s := newOverlayScene(t, false)
	var open map[string]bool
	var scroll ui.ScrollState
	mount := func() {
		items := []ui.AccordionItem{
			{ID: "a", Title: "Start", Content: ui.Label("info", "Starts at 9 AM.")},
			{ID: "b", Title: "Unavailable", Content: ui.Label("extra", "No slots"), Disabled: true},
			{ID: "c", Title: "End", Content: ui.Label("end", "Ends at 6 PM.")},
		}
		s.mount(lc.Accordion("day", items, open, false, func(v map[string]bool) { open = v }).Width(280),
			lc.ScrollArea("scroll", &scroll, ui.Text("items", "A\nB\nC\nD\nE\nF\nG\nH\nI\nJ")).Width(180).Height(120))
	}
	mount()
	s.key("day/a/trigger", "Down")
	mount()
	if s.Focused() != "day/c/trigger" {
		t.Fatal("keyboard did not skip a disabled header", s.Focused())
	}
	s.check(s.Key(ui.KeyEvent{Key: "Enter"}))
	mount()
	if !open["c"] {
		t.Fatal("header did not expand")
	}
	s.key("scroll", "End")
	_, limit := scroll.Limits()
	if limit <= 0 || scroll.Y != limit {
		t.Fatal("viewport did not scroll to the end", scroll.Y, limit)
	}
	s.key("scroll", "Home")
	if scroll.Y != 0 {
		t.Fatal("viewport did not return home")
	}
}

func TestBoundRingAndFeedbackClock(t *testing.T) {
	for _, dark := range []bool{false, true} {
		s := newOverlayScene(t, dark)
		fraction := state.New(nil, .0)
		s.mount(lc.ProgressRing("progress", "Upload", 0).BindValue(fraction))
		render := func() []byte { im, err := s.RenderScaled(1.25, nil); s.check(err); return im.Pix }
		initial := render()
		fraction.Set(.72)
		s.check(s.FlushBindings())
		bound := render()
		s.mount(lc.ProgressRing("progress", "Upload", .72))
		if bytes.Equal(initial, bound) || !bytes.Equal(bound, render()) {
			t.Fatal("bound progress did not match remount")
		}
		s.mount(lc.Skeleton("placeholder", 160, 16), lc.Spinner("load", "Loading"))
		if !s.NeedsAnimation() {
			t.Fatal("missing animation schedule")
		}
		a := render()
		s.check(s.Advance(320 * time.Millisecond))
		if bytes.Equal(a, render()) {
			t.Fatal("feedback ignored clock")
		}
		s.SetActive(false)
		if s.NeedsAnimation() {
			t.Fatal("inactive scene requested frames")
		}
		s.SetActive(true)
		theme := lc.Theme(dark)
		theme.ReduceMotion = true
		s.check(s.SetTheme(theme))
		a = render()
		s.check(s.Advance(time.Second))
		if s.NeedsAnimation() || !bytes.Equal(a, render()) {
			t.Fatal("reduced motion scheduled or changed frames")
		}
	}
}
