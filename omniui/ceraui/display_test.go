package ceraui

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"testing"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

func displaySurface(t *testing.T, theme ui.Theme) *ui.Surface {
	t.Helper()
	s, err := ui.NewSurface(560, 480, theme)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func displayMount(t *testing.T, s *ui.Surface, e ...*ui.Element) {
	t.Helper()
	if err := s.Mount(ui.Column("root", e...).Padding(20).Gap(12)); err != nil {
		t.Fatal(err)
	}
}
func displayKey(t *testing.T, s *ui.Surface, k string) {
	t.Helper()
	if err := s.Key(ui.KeyEvent{Key: k}); err != nil {
		t.Fatal(err)
	}
}
func displayBounds(t *testing.T, s *ui.Surface, id string) ui.Rect {
	t.Helper()
	r, ok := s.Bounds(id)
	if !ok {
		t.Fatalf("missing %s", id)
	}
	return r
}
func displayClick(t *testing.T, s *ui.Surface, id string, events ...string) {
	t.Helper()
	r := displayBounds(t, s, id)
	for _, kind := range events {
		if err := s.Pointer(ui.PointerEvent{Kind: kind, X: r.X + r.W/2, Y: r.Y + r.H/2}); err != nil {
			t.Fatal(err)
		}
	}
}
func displayRender(t *testing.T, s *ui.Surface, scale float64) *image.RGBA {
	t.Helper()
	img, err := s.RenderScaled(scale, nil)
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func TestDisplayAvatarSnapshotAndOverlap(t *testing.T) {
	c := Theme{}
	s := displaySurface(t, c.Base())
	src := image.NewRGBA(image.Rect(10, 15, 20, 19))
	red := color.RGBA{R: 240, A: 255}
	for x := 13; x < 17; x++ {
		for y := 15; y < 19; y++ {
			src.SetRGBA(x, y, red)
		}
	}
	member := c.Avatar("member", "Person", src)
	clear(src.Pix)
	displayMount(t, s, member, c.AvatarGroup("team", []ui.AvatarMember{{Name: "李 白"}, {Name: "Tao"}}, AvatarGroupOptions{Limit: 2, Total: 6}))
	img := displayRender(t, s, 2)
	if got := img.RGBAAt(84, 84); got != red {
		t.Fatalf("uncropped or borrowed avatar: %v", got)
	}
	a, b := displayBounds(t, s, "team/0"), displayBounds(t, s, "team/more")
	if a.W != 44 || b.X-a.X != 68 {
		t.Fatalf("bad overlap %+v %+v", a, b)
	}
}

func TestDisplayDisclosureKeyboardAndCancellation(t *testing.T) {
	c := Theme{}
	s := displaySurface(t, c.Base())
	var open map[string]bool
	build := func(multiple bool) {
		displayMount(t, s, c.Accordion("acc", []ui.AccordionItem{
			{ID: "a", Title: "A", Content: ui.Text("first", "First")},
			{ID: "b", Title: "B", Content: ui.Text("other", "Other"), Disabled: true},
			{ID: "c", Title: "C", Content: ui.Text("last", "Last")},
		}, open, multiple, func(v map[string]bool) { open = v }))
	}
	build(false)
	if !s.Focus("acc/a/trigger") || s.Focus("acc/b/trigger") {
		t.Fatal("disabled/focus")
	}
	displayKey(t, s, "Enter")
	build(false)
	if !open["a"] {
		t.Fatal(open)
	}
	displayKey(t, s, "Down")
	build(false)
	if s.Focused() != "acc/c/trigger" {
		t.Fatal(s.Focused())
	}
	displayKey(t, s, "Enter")
	build(true)
	if open["a"] || !open["c"] {
		t.Fatal(open)
	}
	if _, present := s.Bounds("first"); present {
		t.Fatal("closed content still mounted")
	}
	displayClick(t, s, "acc/a/trigger", "down", "cancel")
	if open["a"] {
		t.Fatal("cancel toggled accordion")
	}
	displayClick(t, s, "acc/a/trigger", "down", "up")
	if !open["a"] || !open["c"] {
		t.Fatal(open)
	}
}

func TestDisplayPaginationCarouselChipAndTable(t *testing.T) {
	c := Theme{}
	s := displaySurface(t, c.Base())
	page, slide, removed := 1, 0, false
	build := func() {
		displayMount(t, s,
			c.Pagination("nav", page, 9, func(v int) { page = v }),
			c.Carousel("slides", "Samples", slide, []*ui.Element{ui.Text("x", "X"), ui.Text("y", "Y")}, func(v int) { slide = v }),
			c.Chip("tag", "Ceramic", func() { removed = true }),
		)
	}
	build()
	if s.Focus("nav/prev") {
		t.Fatal("first page has enabled Previous")
	}
	displayClick(t, s, "nav/page/3", "down", "up")
	build()
	if page != 3 {
		t.Fatal(page)
	}
	displayBounds(t, s, "nav/page/4")
	if _, ok := s.Bounds("nav/page/1"); ok {
		t.Fatal("stale page window")
	}
	displayClick(t, s, "slides/prev", "down", "up")
	build()
	if slide != 1 {
		t.Fatal("carousel failed to wrap")
	}
	displayBounds(t, s, "y")
	displayClick(t, s, "tag/remove", "down", "up")
	if !removed {
		t.Fatal("tag not removed")
	}
	state := &ui.ScrollState{}
	displayMount(t, s, c.Table("grid", state, []string{"A", "B"}, make([][]string, 12)))
	if err := s.Wheel(ui.WheelEvent{X: 80, Y: 80, DeltaY: 100}); err != nil || state.Y == 0 {
		t.Fatal("table wheel", err, state.Y)
	}
}

func TestDisplayProgressAndMotion(t *testing.T) {
	for _, x := range []struct{ value, max, want float64 }{
		{68, 0, .68}, {8, 4, 1}, {-1, 1, 0}, {25, math.NaN(), .25}, {math.Inf(1), 100, 0}, {math.NaN(), 5, 0},
	} {
		if got := progressFraction(x.value, []float64{x.max}); got != x.want {
			t.Fatalf("%+v got %v", x, got)
		}
	}
	for _, dark := range []bool{false, true} {
		for _, reduce := range []bool{false, true} {
			c := Theme{Glaze: Celadon, Dark: dark}
			theme := c.Base()
			theme.ReduceMotion = reduce
			s := displaySurface(t, theme)
			displayMount(t, s, c.Progress("bar", "Upload", 50), c.ProgressRing("ring", "Storage", 25),
				c.Spinner("spinner", "Loading"), c.Skeleton("skeleton").Width(170))
			r := displayBounds(t, s, "ring")
			if r.W != 86 || r.H != 86 {
				t.Fatal(r)
			}
			img := displayRender(t, s, 1)
			left, right := img.RGBAAt(60, 24), img.RGBAAt(220, 24)
			if left == right || (left.R > right.R) != dark {
				t.Fatalf("value/track colors %v %v", left, right)
			}
			if s.NeedsAnimation() == reduce {
				t.Fatal("wrong motion schedule")
			}
			if err := s.Advance(200 * time.Millisecond); err != nil {
				t.Fatal(err)
			}
			frame := displayRender(t, s, 1)
			if bytes.Equal(img.Pix, frame.Pix) != reduce {
				t.Fatal("wrong frame clock")
			}
			displayMount(t, s, ui.Text("idle", "Idle"))
			if s.NeedsAnimation() {
				t.Fatal("animations survived unmount")
			}
		}
	}
}

func TestDisplayMenuNavigationAndDismiss(t *testing.T) {
	c := Theme{}
	s := displaySurface(t, c.Base())
	state := &DropdownState{}
	chosen := 0
	build := func() {
		displayMount(t, s, c.DropdownMenu("menu", "Menu", state, []Action{
			{Label: "First", OnSelect: func() { chosen = 1 }},
			{Label: "Disabled", Disabled: true},
			{Label: "Last", OnSelect: func() { chosen = 3 }},
		}))
	}
	build()
	if !s.Focus("menu/trigger") {
		t.Fatal("missing trigger")
	}
	displayKey(t, s, "Down")
	build()
	if s.Focused() != "menu/item/0" {
		t.Fatal(s.Focused())
	}
	popup := displayBounds(t, s, "menu/popup")
	if popup.W != 170 {
		t.Fatalf("wrong menu width: %v", popup.W)
	}
	displayKey(t, s, "Down")
	build()
	if s.Focused() != "menu/item/2" {
		t.Fatal(s.Focused())
	}
	displayKey(t, s, "Enter")
	build()
	if state.Open || chosen != 3 || s.Focused() != "menu/trigger" {
		t.Fatal(state.Open, chosen, s.Focused())
	}
	displayKey(t, s, "Up")
	build()
	displayKey(t, s, "Tab")
	build()
	if state.Open || s.Focused() != "menu/trigger" {
		t.Fatal("Tab did not dismiss")
	}
}

func TestDisplayCommandSearchRankingAndIME(t *testing.T) {
	c := Theme{}
	s := displaySurface(t, c.Base())
	state := &CommandState{Open: true}
	var selected string
	build := func() {
		var items []Action
		for _, name := range []string{"Afternoon tea", "Tea set", "茶 · Tea", "Tea"} {
			items = append(items, Action{Label: name, OnSelect: func() { selected = name }, Disabled: name == "Tea"})
		}
		displayMount(t, s, c.Command("cmd", "Search", state, items))
	}
	build()
	if s.Focused() != "cmd/search/input" {
		t.Fatal(s.Focused())
	}
	if err := s.TextInput(" tEa "); err != nil {
		t.Fatal(err)
	}
	build()
	if _, ok := s.Bounds("cmd/item/3"); ok {
		t.Fatal("disabled action included")
	}
	if displayBounds(t, s, "cmd/item/2").Y >= displayBounds(t, s, "cmd/item/1").Y {
		t.Fatal("exact match should be first")
	}
	s.SetComposition("茶")
	displayKey(t, s, "Enter")
	if selected != "" || !state.Open {
		t.Fatal("IME preedit activated action")
	}
	displayKey(t, s, "Escape")
	if !state.Open {
		t.Fatal("IME escape dismissed dialog")
	}
	displayKey(t, s, "Down")
	build()
	displayKey(t, s, "Enter")
	if state.Open || selected != "Tea set" || state.Query.String() != "" {
		t.Fatal(state.Open, selected, state.Query.String())
	}
}

func TestDisplayTooltipModalAndToastLifetimes(t *testing.T) {
	c := Theme{Dark: true}
	s := displaySurface(t, c.Base())
	manager := &ui.ToastManager{}
	manager.Add(ui.ToastOptions{ID: "saved", Title: "Saved", Duration: 4 * time.Second})
	open := false
	build := func() {
		displayMount(t, s, c.Button("trigger", "Show", func() { open = true }), c.Tooltip("tip", "trigger", "Details"),
			c.Dialog("panel", "Panel", open, func() { open = false }, c.Button("confirm", "Confirm", nil)).AutoFocus("confirm"), c.Toast("notifications", manager))
	}
	build()
	if !s.Focus("trigger") {
		t.Fatal("trigger focus")
	}
	displayBounds(t, s, "tip")
	displayKey(t, s, "Escape")
	if _, ok := s.Bounds("tip"); ok {
		t.Fatal("tooltip still open")
	}
	displayKey(t, s, "Enter")
	build()
	if s.Focused() != "confirm" || s.Focus("trigger") {
		t.Fatal("modal focus leak")
	}
	displayKey(t, s, "Escape")
	build()
	if open || s.Focused() != "trigger" {
		t.Fatal("focus not returned")
	}
	displayClick(t, s, "notifications/saved", "move")
	if err := s.Advance(5 * time.Second); err != nil || manager.Count() != 1 {
		t.Fatal("hover timed out", err)
	}
	if err := s.Pointer(ui.PointerEvent{Kind: "leave"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Advance(9 * time.Second); err != nil || manager.Count() != 0 {
		t.Fatal("deadline missed", err)
	}
}
