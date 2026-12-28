package main

import (
	"fmt"
	ui "github.com/herlanai/omnigo/omniui/baseui"
	c "github.com/herlanai/omnigo/omniui/ceraui"
	"github.com/herlanai/omnigo/omniui/icon/lucide"
	"time"
)

func controlExamples() map[string]func(c.Theme) *ui.Element {
	var upload uploadDemo
	var nav dockDemo
	saved, saving, favorite, alerts, quiet, bookmark, original := false, false, false, true, false, false, true
	now, until := time.Duration(0), time.Duration(0)
	light, shape, period, tab, dock := "sun", "Bowl", "week", "studio", "home"
	volume, brightness := 62., 68.
	rangeValue := ui.RangeSliderState{Low: 24, High: 72}
	score := 4
	formats := []string{"bold"}
	icon := func(id, name string, size float64) *ui.Element {
		return ui.Icon(id, "", lucide.Must(name), ui.IconOptions{Size: size, StrokeWidth: 1.75})
	}
	row := func(id string, parts ...*ui.Element) *ui.Element {
		return ui.Row(id, parts...).Gap(12).BoxLayout(ui.BoxLayout{AlignItems: ui.BoxCenter, Justify: ui.BoxCenter})
	}
	return map[string]func(c.Theme) *ui.Element{
		"UploadPanel": func(t c.Theme) *ui.Element { return upload.panel(t, true, 500) },
		"ActionDock":  func(t c.Theme) *ui.Element { return nav.dock(t, true, 380) },
		"Surface": func(t c.Theme) *ui.Element {
			return t.Surface("body", ui.Label("title", "素瓷").FontWeight(600).FontSize(18), ui.Text("description", "温润的釉面，细腻的触感。").Muted(true)).Width(266).Gap(10).Padding(26)
		},
		"Button": func(t c.Theme) *ui.Element {
			label := "保存"
			o := c.ButtonOptions{Variant: c.Primary, Loading: saving}
			if saved {
				label = "已保存"
				o.Icon = lucide.Check()
			}
			return row("actions", t.Button("clear", "重置", func() { saved = false }).Disabled(!saved), t.Button("save", label, func() { saving = true; until = now + 900*time.Millisecond }, o).Disabled(saved || saving)).Gap(16).ObserveFrame(func(at time.Duration, active, reduced bool) {
				now = at
				if active && saving && at >= until {
					saving = false
					saved = true
				}
			}).WakeAfter(func(at time.Duration) time.Duration {
				if o.Loading && !saving {
					return time.Millisecond
				}
				if saving {
					return max(time.Millisecond, until-at)
				}
				return 0
			})
		},
		"IconButton": func(t c.Theme) *ui.Element {
			return t.IconButton("heart", "收藏", lucide.Must("heart"), func() { favorite = !favorite }, c.ButtonOptions{Selected: favorite})
		},
		"ButtonGroup": func(t c.Theme) *ui.Element {
			var parts []*ui.Element
			for i, name := range []string{"sun", "cloud", "moon"} {
				opts := c.ButtonOptions{Variant: c.Ghost}
				if light == name {
					opts.Variant = c.Default
				}
				parts = append(parts, t.IconButton("light/"+name, []string{"日光", "漫射光", "夜光"}[i], lucide.Must(name), func() { light = name }, opts).Checked(light == name))
			}
			return t.ButtonGroup("light", parts...).Label("工作室采光")
		},
		"Switch": func(t c.Theme) *ui.Element {
			return ui.Column("controls",
				row("alerts", icon("bell", "bell", 18), ui.Label("a", "展讯提醒").Grow(1), t.Switch("alerts/control", "", alerts, func(v bool) { alerts = v }).Label("展讯提醒")),
				row("quiet", icon("moon", "moon", 18), ui.Label("q", "勿扰模式").Grow(1), t.Switch("quiet/control", "", quiet, func(v bool) { quiet = v }).Label("勿扰模式")),
				row("brightness", icon("sun", "sun", 19), t.Slider("level", "亮度", brightness, 0, 100, 1, func(n float64) { brightness = n }).Height(24).Grow(1), ui.Label("value", fmt.Sprintf("%.0f%%", brightness)).Width(44))).Width(330).Gap(18)
		},
		"Slider": func(t c.Theme) *ui.Element {
			return row("sound", icon("volume", "volume-2", 23), t.Slider("value", "音量", volume, 0, 100, 1, func(n float64) { volume = n }).Grow(1)).Width(268)
		},
		"RangeSlider": func(t c.Theme) *ui.Element {
			return t.RangeSlider("range", "范围", &rangeValue, ui.RangeSliderOptions{Max: 100, Step: 1}).Width(260)
		},
		"SegmentedControl": func(t c.Theme) *ui.Element {
			amount := map[string]float64{"day": 36, "week": 68, "month": 91}[period]
			return ui.Column("period", t.SegmentedControl("periods", []c.Choice{{Value: "day", Label: "日"}, {Value: "week", Label: "周"}, {Value: "month", Label: "月"}}, period, func(v string) { period = v }),
				row("summary", ui.Label("goal", "进度"), t.Progress("progress", "目标", amount).Grow(1), ui.Label("percent", fmt.Sprintf("%.0f%%", amount)))).Width(246).Gap(18)
		},
		"Checkbox": func(t c.Theme) *ui.Element {
			return t.Checkbox("keep", "保留原片", original, func(v bool) { original = v })
		},
		"RadioGroup": func(t c.Theme) *ui.Element {
			return t.RadioGroup("shape", []c.Choice{{Value: "Cup", Label: "杯"}, {Value: "Bowl", Label: "碗"}, {Value: "Vase", Label: "瓶"}}, shape, func(v string) { shape = v }).Label("器型")
		},
		"Toggle": func(t c.Theme) *ui.Element {
			return t.Toggle("bookmark", "收藏", bookmark, func(v bool) { bookmark = v }, c.ButtonOptions{Icon: lucide.Must("bookmark")})
		},
		"ToggleGroup": func(t c.Theme) *ui.Element {
			return t.ToggleGroup("format", []c.Choice{{Value: "bold", Label: "粗体"}, {Value: "italic", Label: "斜体"}}, formats, func(v []string) { formats = v })
		},
		"Rating": func(t c.Theme) *ui.Element { return t.Rating("rating", "评分", score, 5, func(n int) { score = n }) },
		"Dock": func(t c.Theme) *ui.Element {
			items := []c.Choice{{Value: "home", Label: "首页", Icon: lucide.Must("house")}, {Value: "explore", Label: "探索", Icon: lucide.Must("compass")}, {Value: "alerts", Label: "通知", Icon: lucide.Must("bell")}, {Value: "profile", Label: "个人资料", Icon: lucide.Must("user")}}
			return t.Dock("dock", items, dock, func(v string) { dock = v }).Width(238)
		},
		"Tabs": func(t c.Theme) *ui.Element {
			return t.Tabs("tabset", []c.Choice{{Value: "studio", Label: "工作室"}, {Value: "collection", Label: "作品集"}}, tab, func(v string) { tab = v }, map[string]*ui.Element{
				"studio":     row("intro", ui.Text("about", "景德镇 · 素瓷工作室")),
				"collection": row("list", ui.Text("pieces", "白瓷瓶 · 青釉茶盏 · 薄胎碗")),
			}).Width(260)
		},
	}
}
