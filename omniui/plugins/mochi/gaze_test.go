package mochi

import (
	"image/color"
	"math"
	"testing"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

// Render the face in isolation against black to catch a tilted eye or a
// cheek straying outside the silhouette as it looks around the window.
func TestGazeFitsSilhouette(t *testing.T) {
	const size = 100
	theme := ui.NewTheme(true)
	theme.Background = color.NRGBA{A: 255}
	s, err := ui.NewSurface(size, size, theme)
	check(t, err)
	defer s.Close()
	var state State
	var x, y float64
	o := Options{Color: theme.Background, Eyes: color.NRGBA{R: 255, G: 255, B: 255, A: 255}}
	check(t, s.Mount(ui.Canvas("pose", "", func(p *ui.Painter, r ui.Rect) {
		state.draw(p, r, Flat, o, Idle, 0, x, y)
	})))
	for shape := Ghost; shape <= Octopus; shape++ {
		o.Shape = shape
		worst := -1.
		var expression Expression
		for e := Neutral; e <= Sleepy; e++ {
			o.Expression = e
			for i := range 8 {
				x, y = math.Sincos(float64(i) * math.Pi / 4)
				img := paint(t, s, 1)
				left, top := math.Round(3+2.5*x), math.Round(3+2*y)
				for j := range size {
					for k := range size {
						if img.RGBAAt(k, j).R < 128 {
							continue
						}
						d := outline(shape, (float64(k)+.5-left)/47-1, (float64(j)+.5-top)/47-1)
						if d > worst {
							worst, expression = d, e
						}
					}
				}
			}
		}
		if worst > -.01 {
			t.Errorf("shape %d expression %d, edge distance %f", shape, expression, worst)
		}
	}
}
