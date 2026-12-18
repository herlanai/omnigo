package film

import (
	"github.com/herlanai/omnigo/omniui/plugins/motion/animation"
	"github.com/herlanai/omnigo/omniui/plugins/motion/timeline"
	"testing"
)

func TestAdaptiveArtwork(t *testing.T) {
	base, err := New(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, size := range timeline.VideoPresets() {
		c, err := Resize(base, size)
		if err != nil {
			t.Fatal(err)
		}
		f := animation.Frame{Width: c.Width / c.Scale, Height: c.Height / c.Scale}
		r := artwork(f)
		if r.W != r.H || r.X < 0 || r.Y < 0 || r.X+r.W > float64(f.Width) || r.Y+r.H > float64(f.Height) {
			t.Fatal(size, r)
		}
		vis, err := Visualizer(c.Sound, size.Label(), "", 120)
		if err != nil || vis.Width != size.Width || vis.Height != size.Height || vis.Frames != base.Frames {
			t.Fatal(size, err)
		}
	}
}
