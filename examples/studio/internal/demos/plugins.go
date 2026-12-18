package demos

import (
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/plugins/borderbeam"
	dshgo "github.com/herlanai/omnigo/omniui/plugins/dsh-go"
	"github.com/herlanai/omnigo/omniui/plugins/glass"
	"image/color"
	"strings"
)

type pluginState struct {
	motion                            *motionDemo
	panel                             *dshgo.Panel
	terminal                          *terminalDemo
	beam                              borderbeam.State
	beamSamples                       [4]borderbeam.State
	beamInitialized                   bool
	beamHidden                        bool
	beamSpeed, beamStrength, beamGlow float64
	preset                            borderbeam.Preset
	paused, opaque                    bool
	arcade                            *catchGame
}

func (d *Demo) pluginContent() *ui.Element {
	if !strings.HasPrefix(d.ID, "plugin/") {
		return nil
	}
	if d.plugins == nil {
		d.plugins = &pluginState{}
	}
	s := d.plugins
	switch d.ID {
	case "plugin/motion":
		return d.motionContent()
	case "plugin/sqlite":
		return d.sqliteContent()
	case "plugin/omnibrowser":
		return d.browserContent()
	case "plugin/terminal":
		return d.terminalContent()

	case "plugin/borderbeam":
		return d.borderBeamContent()
	case "plugin/glass":
		return ui.Column("plugin", ui.Switch("opaque", "Reduce transparency", s.opaque, func(v bool) { s.opaque = v }), ui.Column("backdrop", glass.Box("glass", glass.Options{Refraction: 5, Opaque: s.opaque}, ui.Text("glass/title", "Backdrop blur and refraction"), ui.Button("glass/action", "Try interaction", d.click).Variant(ui.Outline))).Padding(24).PaintSurface(func(p *ui.Painter, r ui.Rect) {
			for i := 0; i < 12; i++ {
				p.Fill(ui.Rect{X: r.X + float64(i)*r.W/12, Y: r.Y, W: r.W / 12, H: r.H}, color.NRGBA{uint8(40 + i*14), uint8(140 - i*7), 180, 255}, 0)
			}
		}))
	case "plugin/scene3d", "plugin/game":
		if s.arcade == nil {
			s.arcade = newCatchGame()
		}
		return s.arcade.view(d.ID == "plugin/scene3d")

	}
	return nil
}
