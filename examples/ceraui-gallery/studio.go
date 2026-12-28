package main

import (
	ui "github.com/herlanai/omnigo/omniui/baseui"
	c "github.com/herlanai/omnigo/omniui/ceraui"
	"github.com/herlanai/omnigo/omniui/icon/lucide"
	"image/color"
	"time"
)

type uploadDemo struct {
	state        c.UploadState
	request      *c.UploadRequest
	started, now time.Duration
}

func (d *uploadDemo) panel(t c.Theme, zh bool, width float64) *ui.Element {
	o := c.UploadOptions{Width: width, Hint: "Local demo"}
	if zh {
		o.Locale = "zh"
		o.Hint = "本地模拟"
	}
	o.OnBrowse = func() {
		d.state.Select(o, c.UploadFile{Name: "Glaze Study.mov", Size: 84000000, Type: "video/quicktime"})
	}
	o.OnUpload = func(_ c.UploadFile, r *c.UploadRequest) { d.request = r; d.started = d.now }
	busy := d.state.Busy()
	return t.UploadPanel("studio/upload", &d.state, o).ObserveFrame(func(now time.Duration, active, reduced bool) {
		d.now = now
		if !active || !d.state.Busy() {
			return
		}
		amount := float64(now-d.started) / float64(4*time.Second)
		if amount >= 1 || reduced {
			d.request.Finish(nil)
		} else {
			d.request.Progress(100*amount, int(4-4*amount)+1)
		}
	}).WakeAfter(func(time.Duration) time.Duration {
		// The desktop host mounts View before it advances the frame clock.
		// Schedule one final rebuild to expose completion in the button and AX tree.
		if busy && !d.state.Busy() {
			return time.Millisecond
		}
		if d.state.Busy() {
			return time.Second / 30
		}
		return 0
	})
}

type dockDemo struct {
	current string
	alerts  int
}

func (d *dockDemo) dock(t c.Theme, zh bool, width float64) *ui.Element {
	if d.current == "" {
		d.current = "files"
	}
	names := []string{"Home", "Files", "Alerts", "Account"}
	plus := "Add"
	if zh {
		names = []string{"首页", "文件", "通知", "我的"}
		plus = "添加"
	}
	items := []c.ActionDockItem{
		{Value: "home", Icon: lucide.Must("house"), Label: names[0]},
		{Value: "files", Icon: lucide.Must("folder"), Label: names[1]},
		{Value: "alerts", Icon: lucide.Must("bell"), Label: names[2], Badge: d.alerts},
		{Value: "account", Icon: lucide.Must("user"), Label: names[3]},
	}
	return t.ActionDock("studio/dock", items, c.ActionDockOptions{Width: width, Value: d.current, ActionLabel: plus, OnChange: func(v string) {
		d.current = v
		if v == "alerts" {
			d.alerts = 0
		}
	}, OnAction: func() { d.alerts++ }})
}

func studio(t c.Theme) *ui.Element {
	place := func(e *ui.Element, x, y float64) *ui.Element {
		return e.BoxLayout(ui.BoxLayout{Absolute: true, Left: x, Top: y})
	}
	up := new(uploadDemo)
	dock := new(dockDemo)
	bg := color.NRGBA{R: 216, G: 216, B: 216, A: 255}
	if t.Dark {
		bg = color.NRGBA{R: 34, G: 33, B: 32, A: 255}
	}
	return ui.Column("workroom",
		place(up.panel(t, false, 500), 230, 56),
		place(dock.dock(t, false, 385), 287.5, 574),
		place(t.IconButton("back", "Back", lucide.Must("arrow-left"), nil, c.ButtonOptions{Size: c.Small}), 906, 22),
		place(t.Button("play", "Play demo", nil, c.ButtonOptions{Icon: lucide.Must("play")}).Width(122).Height(39).FontSize(13), 818, 68),
		place(t.Button("language", "中", nil, c.ButtonOptions{Variant: c.Ghost}).Width(34).Height(34), 906, 119),
		place(t.IconButton("theme", "Dark", lucide.Must("moon"), nil, c.ButtonOptions{Variant: c.Ghost, Size: c.Small}), 906, 165),
	).PaintSurface(func(p *ui.Painter, r ui.Rect) { p.Fill(r, bg, 0) })
}
