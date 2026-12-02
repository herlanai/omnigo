package demos

import (
	"fmt"
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/plugins/borderbeam"
	dshgo "github.com/herlanai/omnigo/omniui/plugins/dsh-go"
	"github.com/herlanai/omnigo/omniui/plugins/glass"
	"github.com/herlanai/omnigo/omniui/plugins/terminal"
	"image/color"
	"strings"
)

type pluginState struct {
	panel                             *dshgo.Panel
	terminal                          *terminal.Screen
	terminalCounter                   int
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
	case "plugin/sqlite":
		return d.sqliteContent()
	case "plugin/omnibrowser":
		return d.browserContent()
	case "plugin/terminal":
		if s.terminal == nil {
			s.terminal, _ = terminal.NewScreen(64, 14)
			s.terminal.Feed([]byte("OmniGo VT viewport\r\n\x1b[32mREADY\x1b[0m  ANSI colors and cursor control\r\n\x1b[1mBold text\x1b[0m and \x1b[38;2;50;150;230mtrue color\x1b[0m\r\n\r\nKeyboard input is echoed below.\r\n> "))
		}
		return ui.Column("plugin", ui.Text("terminal/info", "VT preview · input is echoed; no shell is launched").Wrap(true), ui.Row("terminal/actions", ui.Button("terminal/append", "Append output", func() {
			s.terminalCounter++
			s.terminal.Feed([]byte(fmt.Sprintf("\r\n\x1b[36mOutput %d\x1b[0m\r\n> ", s.terminalCounter)))
		}).Variant(ui.Outline), ui.Button("terminal/clear", "Clear screen", func() { s.terminal.Feed([]byte("\x1b[2J\x1b[H> ")) }).Variant(ui.Outline)), ui.ScrollArea("terminal/scroll", d.Scroll, terminal.View("terminal/view", s.terminal, terminal.ViewOptions{OnInput: func(data []byte) {
			if string(data) == "\r" {
				data = []byte("\r\n> ")
			}
			s.terminal.Feed(data)
		}})).HorizontalScroll(true).Height(280))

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
