package playground

import (
	"testing"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/plugins/mochi"
)

func TestAvatarLab(t *testing.T) {
	for _, dark := range []bool{false, true} {
		l := New(dark)
		s, err := ui.NewSurface(Width, Height, l.Theme())
		expect := func(err error) {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
		}
		expect(err)
		defer s.Close()
		mount := func() { t.Helper(); expect(l.BeforeRender(s)); expect(s.Mount(l.View())) }
		click := func(id string) {
			t.Helper()
			r, ok := s.VisibleBounds(id)
			if !ok || r.W == 0 || r.H == 0 {
				t.Fatalf("unreachable %s %+v", id, r)
			}
			for _, kind := range []string{"down", "up"} {
				expect(s.Pointer(ui.PointerEvent{Kind: kind, X: r.X + r.W/2, Y: r.Y + r.H/2}))
			}
			mount()
		}
		mount()
		for _, id := range []string{"shape/Cloud", "color/Coral", "expression/trigger", "expression/option/Happy", "mode/Notify"} {
			click(id)
		}
		o := l.config()
		if o.Shape != mochi.Cloud || o.Expression != mochi.Happy || o.Mode != mochi.Notify || o.Color != rgb(0xf05265) {
			t.Fatalf("inspector failed: %+v", o)
		}
		click("follow")
		click("loop")
		if !l.loop || l.follow || len(l.config().Cycle) != len(modes) {
			t.Fatal("playback settings")
		}
		if !s.Focus("size") {
			t.Fatal("size not focusable")
		}
		expect(s.Key(ui.KeyEvent{Key: "Left"}))
		mount()
		if l.size != 224 {
			t.Fatal("keyboard size", l.size)
		}
		click("pause")
		expect(s.Advance(time.Second))
		if !l.paused || s.NeedsAnimation() {
			t.Fatal("pause left frames scheduled")
		}
		click("theme")
		if l.Dark == dark {
			t.Fatal("theme did not switch")
		}
		click("reset")
		if l.shape != mochi.Ghost || l.mode != mochi.Idle || l.size != 228 || l.paused || l.loop {
			t.Fatal("reset")
		}
		for _, width := range []int{Width, MinWidth} {
			expect(s.Resize(width, Height))
			mount()
			for _, id := range []string{"flat", "plush", "follow", "shape/Hexagon", "expression/trigger", "mode/Burst"} {
				r, _ := s.Bounds(id)
				v, _ := s.VisibleBounds(id)
				if v.W < 1 || v.H < 1 || r.W-v.W > 1 || r.H-v.H > 1 {
					t.Fatalf("clipped %s at width %d %+v vs %+v", id, width, r, v)
				}
			}
			_, err = s.Render()
			expect(err)
		}
	}
}
