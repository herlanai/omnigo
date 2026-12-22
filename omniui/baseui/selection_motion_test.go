package baseui

import (
	"testing"
	"time"
)

func TestSelectionMotionReversalAndIdle(t *testing.T) {
	s, err := NewSurface(160, 40, NewTheme(false))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	mount := func(on bool) {
		if err := s.Mount(Row("root", Switch("s", "", on, nil), Radio("r", "", on, nil), Checkbox("c", "", on, nil))); err != nil {
			t.Fatal(err)
		}
	}
	check := func(want float64) {
		t.Helper()
		for _, id := range []string{"s", "r", "c"} {
			if got := s.selectionPosition(s.entries[s.index[id]].element); got != want {
				t.Fatalf("%s position %g want %g", id, got, want)
			}
		}
	}
	mount(false)
	if s.NeedsAnimation() {
		t.Fatal("animated on first mount")
	}
	mount(true)
	if delay, ok := s.NextWakeup(); !ok || delay != time.Second/60 {
		t.Fatal(delay, ok)
	}
	check(0)
	if err := s.Advance(selectionDuration / 2); err != nil {
		t.Fatal(err)
	}
	mount(true)
	check(.5)
	mount(false)
	check(.5)
	if err := s.Advance(selectionDuration); err != nil {
		t.Fatal(err)
	}
	check(.25)
	s.TakeDirty()
	if err := s.Advance(2 * selectionDuration); err != nil {
		t.Fatal(err)
	}
	check(0)
	if !s.TakeDirty() || s.NeedsAnimation() {
		t.Fatal("missing final repaint or idle timer still running")
	}
	mount(true)
	s.SetActive(false)
	s.SetActive(true)
	check(1)
	if s.NeedsAnimation() {
		t.Fatal("stale animation on resume")
	}
	theme := NewTheme(true)
	theme.ReduceMotion = true
	if err := s.SetTheme(theme); err != nil {
		t.Fatal(err)
	}
	mount(false)
	check(0)
	if s.NeedsAnimation() {
		t.Fatal("motion despite reduced motion preference")
	}
}

func TestCalendarGridAlignment(t *testing.T) {
	for _, dark := range []bool{false, true} {
		s, err := NewSurface(280, 360, NewTheme(dark))
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		date := Date{2026, time.November, 1}
		if err := s.Mount(Calendar("cal", NewCalendarState(date), CalendarOptions{})); err != nil {
			t.Fatal(err)
		}
		center := func(id string) (float64, float64) {
			r, ok := s.Bounds("cal/" + id)
			if !ok {
				t.Fatal(id)
			}
			return r.X + r.W/2, r.Y + r.H/2
		}
		x, y := center("month")
		first, py := center("previous")
		last, ny := center("next")
		sun, _ := center("weekday/0")
		sat, _ := center("weekday/6")
		start, _ := center("date/" + date.String())
		end, _ := center("date/" + date.AddDays(6).String())
		if x != 140 || y != py || y != ny || first != sun || sun != start || last != sat || sat != end || first+last != 280 {
			t.Fatal(x, y, first, last, py, ny, sun, sat, start, end)
		}
	}
}

// Compare the actual raster, including the thumb shadow and fractional
// coverage. Use no label so glyph shapes do not affect mirror symmetry.
func TestSwitchMirrorsAtBackingScales(t *testing.T) {
	for _, dark := range []bool{false, true} {
		for _, scale := range []float64{1, 1.25, 2} {
			s, err := NewSurface(128, 40, NewTheme(dark))
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			for _, on := range []bool{false, true} {
				if err := s.Mount(Direction("root", LeftToRight, Switch("s", "", on, nil))); err != nil {
					t.Fatal(err)
				}
				if on {
					if err := s.Advance(selectionDuration / 4); err != nil {
						t.Fatal(err)
					}
				}
				l, err := s.RenderScaled(scale, nil)
				if err != nil {
					t.Fatal(err)
				}
				if err := s.Mount(Direction("root", RightToLeft, Switch("s", "", on, nil))); err != nil {
					t.Fatal(err)
				}
				r, err := s.RenderScaled(scale, nil)
				if err != nil {
					t.Fatal(err)
				}
				for y := 0; y < l.Bounds().Dy(); y++ {
					for x := 0; x < l.Bounds().Dx(); x++ {
						a, b := l.RGBAAt(x, y), r.RGBAAt(l.Bounds().Dx()-1-x, y)
						if a != b {
							t.Fatalf("dark=%t scale=%g on=%t (%d,%d) %v vs %v", dark, scale, on, x, y, a, b)
						}
					}
				}
			}
		}
	}
}

func TestAnimatedRowIndicatorReversesWithoutMovingChildren(t *testing.T) {
	s := surface(t)
	mountTabs := func(value string) {
		mount(t, s, Column("root", Tabs("tabs", "", value, []Option{
			{ID: "one", Label: "A"}, {ID: "two", Label: "Another option"},
		}, nil).AnimateSurface(true)).Padding(7))
	}
	current := func() Rect {
		return s.indicator(s.entries[s.index["tabs"]])
	}
	mountTabs("one")
	first, _ := s.Bounds("tabs/one")
	last, _ := s.Bounds("tabs/two")
	if current() != first || s.NeedsAnimation() {
		t.Fatal("unexpected initial position")
	}
	mountTabs("two")
	if current() != first || !s.NeedsAnimation() {
		t.Fatal("selection jumped")
	}
	if err := s.Advance(selectionDuration / 2); err != nil {
		t.Fatal(err)
	}
	half := current()
	if half.X != (first.X+last.X)/2 || half.W != (first.W+last.W)/2 {
		t.Fatalf("halfway position %v, from %v to %v", half, first, last)
	}
	if r, _ := s.Bounds("tabs/one"); r != first {
		t.Fatal("tab hit target moved")
	}
	mountTabs("one")
	if current() != half {
		t.Fatal("reversing jumped")
	}
	if err := s.Advance(2 * selectionDuration); err != nil {
		t.Fatal(err)
	}
	if current() != first || s.NeedsAnimation() {
		t.Fatal("indicator did not settle")
	}
}
