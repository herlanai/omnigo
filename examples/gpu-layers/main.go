// A GPU-rendered control window with a separate gradient layer preview.
package main

import (
	"fmt"
	"image"
	"image/color"
	"log"

	"github.com/herlanai/omnigo"
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/baseui/gpu"
)

func main() {
	if err := omnigo.Run(omnigo.Options{GoWindow: window}); err != nil {
		log.Fatal(err)
	}
}

func window(_ omnigo.WindowEnvironment) (omnigo.ContentWindowOptions, error) {
	device, err := gpu.Open()
	if err != nil {
		return omnigo.ContentWindowOptions{}, err
	}
	radius := 24.0
	var frame *image.RGBA
	return omnigo.ContentWindowOptions{
		Title: "OmniGo Layers", Width: 560, Height: 370, MinWidth: 560, MinHeight: 370,
		Close: device.Close, Renderer: device,
		BeforeRender: func(*ui.Surface) error {
			if frame != nil {
				return nil
			}
			// Rebuild only when the slider changes. The device and frame stay on the UI thread.
			bottom := color.NRGBA{R: 44, G: 39, B: 154, A: 255}
			teal := color.NRGBA{R: 13, G: 183, B: 177, A: 210}
			layers := []gpu.Layer{
				{Rect: gpu.Rect{X: 48, Y: 27, Width: 256, Height: 142, Color: color.NRGBA{R: 154, G: 123, B: 255, A: 255}}, Radius: float32(radius), Bottom: &bottom},
				{Rect: gpu.Rect{X: 208, Y: 67, Width: 256, Height: 142, Color: color.NRGBA{R: 151, G: 253, B: 243, A: 182}}, Radius: float32(radius), Bottom: &teal},
			}
			var err error
			frame, err = device.RenderLayers(512, 236, color.NRGBA{R: 18, G: 22, B: 37, A: 255}, layers)
			return err
		},
		View: func() *ui.Element {
			return ui.Column("root",
				ui.Canvas("preview", "Overlapping gradient layers", func(p *ui.Painter, r ui.Rect) { p.Image(r, frame, 12) }).Width(512).Height(236),
				ui.Slider("radius", fmt.Sprintf("Corner radius   %.0f px", radius), radius, 0, 70, 1, func(next float64) { radius = next; frame = nil }),
			).Gap(20).Padding(24)
		},
	}, nil
}
