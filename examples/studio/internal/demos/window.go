package demos

import (
	"fmt"
	"github.com/herlanai/omnigo/demo/wingsuit/flight"
	"github.com/herlanai/omnigo/examples/mochi/playground"
	"github.com/herlanai/omnigo/examples/studio/games"
	"github.com/herlanai/omnigo/examples/studio/games/offroad"
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/plugins/liquidclass"
	"github.com/herlanai/omnigo/omniwindow/host"
	"log"
)

// Window configures demonstration content; native resources belong to OmniGo.
func Window(key string, dark bool, services host.WindowServices) (host.ContentWindowOptions, error) {
	if !Supported(key) && key != "web-view" {
		return host.ContentWindowOptions{}, fmt.Errorf("no executable Go demo: %s", key)
	}
	if key == flight.ID {
		return flight.Window(services), nil
	}
	d := New(key)
	d.TitleBarAvailable = services.SupportsTitleBar
	d.RunTask = services.RunTask
	d.WriteClipboard = services.WriteClipboard
	content := host.ContentWindowOptions{Title: "Omni Studio — " + key, Width: 1040, Height: 840, View: d.View, Close: d.Close, DragRegion: "heading", TitleBarHidden: func() bool { return d.TitleBarHidden }}
	for _, c := range games.Controls {
		if key == c.ID {
			content.Title = "Omni Studio — " + c.Title
			content.Width, content.Height = 760, 600
			content.MinWidth, content.MinHeight = 580, 420
			break
		}
	}
	for _, entry := range games.Library {
		if key == entry.ID {
			content.Title = "Omni Studio — " + entry.Title
			content.Width = 720
			content.Height = 580
			break
		}
	}
	if key == offroad.ID {
		d.initRace()
		content.Width, content.Height = 1040, 664
		content.MinWidth, content.MinHeight = 680, 440
		content.TitleBarHidden, content.DragRegion = nil, ""
		content.HandleKey = d.race.Key
		content.AfterMount = func(s *ui.Surface) {
			if s.Focused() != "stage" {
				s.Focus("stage")
			}
		}
	}
	if key == "game/weiqi" {
		content.Width, content.Height = 760, 890
		content.MinWidth = 720
	}
	if key == "plugin/dsh-go" {
		content.DragRegion = "assistant/title"
	}
	if key == glassControlsID {
		d.Palette, d.AppearanceDirty = ui.AccentBlue, true
		content.Title = "Omni Studio — LiquidClass"
		content.MinWidth, content.MinHeight = 760, 560
	}
	if key == "plugin/borderbeam" {
		content.Width, content.Height = 960, 820
	}
	if key == "plugin/motion" {
		content.Title = "Omni Motion"
		d.motionWide = true
		content.Width, content.Height = 1080, 820
		content.MinWidth, content.MinHeight = 900, 560
	}
	content.BeforeRender = func(surface *ui.Surface) error {
		if !d.AppearanceDirty {
			return nil
		}
		theme := ui.ThemePreset(dark, d.Style, d.Palette, d.BoldMenus)
		if key == glassControlsID {
			theme = liquidclass.Theme(dark)
		}
		if err := surface.SetTheme(theme); err != nil {
			return err
		}
		d.AppearanceDirty = false
		return nil
	}
	if key == "plugin/mochi" {
		d.avatars = playground.New(dark)
		content.Title = "Avatar Lab"
		content.Width, content.Height = playground.Width, playground.Height
		content.MinWidth, content.MinHeight = playground.MinWidth, playground.MinHeight
		content.BeforeRender = d.avatars.BeforeRender
	}
	if key == "plugin/terminal" {
		content.Title, content.Width, content.Height = "Terminal", 900, 600
		content.DragRegion, content.TitleBarHidden = "", nil
		d.pluginContent()
		t := d.plugins.terminal
		t.setTitle, t.onExit = services.SetTitle, services.Close
		t.fit(900, 600)
		content.BeforeRender = func(s *ui.Surface) error {
			if r, ok := s.Bounds("root"); ok {
				t.fit(r.W, r.H)
			}
			return nil
		}
		started := false
		content.AfterMount = func(s *ui.Surface) {
			if !started {
				started = true
				t.start(d.RunTask)
			}
			if t.focus {
				s.Focus("terminal/view")
				t.focus = false
			}
		}
	}
	if key == "markdown" {
		content.Title, content.Width, content.Height = "Markdown", 960, 720
		content.MinWidth, content.MinHeight = 620, 360
		before := content.BeforeRender
		content.BeforeRender = func(s *ui.Surface) error {
			if d.markdown != nil {
				if pane, ok := s.Bounds("md/split"); ok {
					if actions, ok := s.Bounds("md/actions"); ok {
						d.markdown.editorHeight = max(60, pane.H-actions.H-8)
					}
				}
			}
			return before(s)
		}
		content.DragRegion, content.TitleBarHidden = "", nil
	}
	if key == "web-view" {
		d.webDemo = &webViewDemo{zoom: 1, dark: dark}
		content.WebView = &host.WebViewOptions{HTML: webDocument(0, dark)}
		content.WebView.OnReady = func(page host.WebPage) { d.webDemo.page = page }
		content.WebView.OnStateReady = func(state *ui.WebViewState) { d.NativeWeb = state }
	}
	return content, nil
}

func (d *Demo) initRace() {
	d.race = offroad.New()
	if err := d.race.EnableMetal(); err != nil {
		log.Printf("offroad: using CPU renderer: %v", err)
	}
	d.play = d.race.View
}
