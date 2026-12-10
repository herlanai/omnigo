package baseui

import (
	"bytes"
	"fmt"
	"golang.org/x/image/font"
	"testing"
	"time"
)

func TestClippedRenderingPreservesPixels(t *testing.T) {
	for _, scale := range []float64{1, 1.5, 2} {
		s, _ := NewSurface(320, 200, NewTheme(false))
		defer s.Close()
		rows := make([]*Element, 80)
		for i := range rows {
			rows[i] = Button(fmt.Sprint(i), "A clipped control", nil).Height(27)
		}
		scroll := &ScrollState{Y: 15}
		if err := s.Mount(ScrollArea("scroll", scroll, rows...).Height(180)); err != nil {
			t.Fatal(err)
		}
		actual, err := s.RenderScaled(scale, nil)
		if err != nil {
			t.Fatal(err)
		}
		// A no-op decoration forces every entry through the uncullable paint path.
		for _, e := range s.entries {
			e.element.paint = func(*Painter, Rect) {}
		}
		reference, err := s.RenderScaled(scale, nil)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(actual.Pix, reference.Pix) {
			t.Fatalf("clipped pixels changed at %gx", scale)
		}
	}
}
func TestFrameCandidatesFollowMountAndDynamicAnimation(t *testing.T) {
	s, _ := NewSurface(320, 200, NewTheme(false))
	defer s.Close()
	calls := 0
	active := false
	e := Text("animated", "status")
	e.onFrame = func(time.Duration, bool, bool) { calls++ }
	e.animating = func() bool { return active }
	if err := s.Mount(e); err != nil {
		t.Fatal(err)
	}
	if s.NeedsAnimation() {
		t.Fatal("inactive animation")
	}
	active = true
	if !s.NeedsAnimation() {
		t.Fatal("dynamic animation lost")
	}
	s.Advance(1)
	if calls != 1 {
		t.Fatalf("frame calls=%d", calls)
	}
	s.Mount(Text("static", "status"))
	removed := calls
	s.Advance(2)
	if calls != removed || s.NeedsAnimation() {
		t.Fatal("stale frame candidate after remount")
	}
}
func TestShortTextWidthCacheDistinguishesFacesAndBounds(t *testing.T) {
	s, _ := NewSurface(320, 200, NewTheme(false))
	defer s.Close()
	for _, size := range []float64{12, 28, 12} {
		v := s.textSurface(Text("text", "Hello").FontSize(size))
		want := float64(font.MeasureString(v.face, "Hello").Ceil())
		if got := v.textWidth("Hello"); got != want {
			t.Fatalf("font size %g: %g != %g", size, got, want)
		}
	}
	for i := 0; i < 5000; i++ {
		s.textWidth(fmt.Sprint("text", i))
	}
	if len(s.textWidths) > 2048 {
		t.Fatal("unbounded cache")
	}
}
