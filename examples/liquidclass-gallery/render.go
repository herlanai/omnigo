package main

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	lc "github.com/herlanai/omnigo/omniui/plugins/liquidclass"
)

func (g *gallery) sample(item entry) *ui.Element {
	g.overlays.preview(item.name)
	if g.display.buffers == nil {
		g.display.init()
	}
	g.display.date.Open = item.name == "DatePicker"
	g.display.color.Open = item.name == "ColorPicker"
	g.display.selectCity.Open = item.name == "Select"
	g.display.combo.Open = item.name == "Combobox"
	return ui.Column("preview", centered("title", ui.Heading("name", item.name, 2), ui.Text("label", item.label).Muted(true).Grow(1)), g.example(item.name)).Padding(32).PaintSurface(g.background)
}
func frame(w, h int, dark bool, scale float64, view *ui.Element) (image.Image, error) {
	s, err := ui.NewSurface(w, h, lc.Theme(dark))
	if err != nil {
		return nil, err
	}
	defer s.Close()
	if err = s.Mount(view); err != nil {
		return nil, err
	}
	if _, sample := s.Bounds("example"); sample {
		for _, id := range []string{"ov/Tooltip/anchor", "ov/HoverCard/anchor"} {
			if _, ok := s.Bounds(id); ok {
				s.Focus(id)
			}
		}
	}
	if err = s.Advance(time.Second); err != nil {
		return nil, err
	}
	return s.RenderScaled(scale, nil)
}
func export(out string, scale float64, overview, tiles bool) error {
	for _, mode := range []string{"light", "dark"} {
		path := filepath.Join(out, mode)
		if err := os.MkdirAll(path, 0755); err != nil {
			return err
		}
		g := newGallery()
		g.dark = mode == "dark"
		save := func(name string, w, h int, root *ui.Element) error {
			pixels, err := frame(w, h, g.dark, scale, root)
			if err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			f, err := os.Create(filepath.Join(path, name+".png"))
			if err != nil {
				return err
			}
			defer f.Close()
			return png.Encode(f, pixels)
		}
		if tiles {
			for i, item := range catalog[:kitCount] {
				h := 228
				switch item.name {
				case "Glass", "Card", "Avatar":
					h = 236
				case "AreaChart", "PieChart", "BarChart", "LineChart", "RadarChart", "RadialChart":
					h = 352
				case "VideoPlayer", "AudioPlayer":
					h = 375
				}
				root := ui.Column("preview", g.tile(i)).PaintSurface(g.background)
				if err := save(item.name, 349, h, root); err != nil {
					return err
				}
			}
			continue
		}
		if err := save("gallery", width, height, g.view()); err != nil {
			return err
		}
		if overview {
			continue
		}
		for _, item := range catalog {
			if err := save(item.name, 720, 560, g.sample(item)); err != nil {
				return err
			}
		}
		fmt.Printf("%s: %d components and overview\n", path, len(catalog))
	}
	return nil
}
