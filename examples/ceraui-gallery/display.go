package main

import (
	"bytes"
	"image/color"
	"math"
	"strconv"
	"strings"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	c "github.com/herlanai/omnigo/omniui/ceraui"
	"github.com/herlanai/omnigo/omniui/icon"
	"github.com/herlanai/omnigo/omniui/icon/lucide"
)

func displaySolid(name string) ui.IconSource {
	data, err := lucide.SVG(name)
	if err != nil {
		panic(err)
	}
	return icon.MustParseSVG(bytes.Replace(data, []byte(`fill="none"`), []byte(`fill="currentColor"`), 1))
}

func displayGlaze(i int, label string, value color.NRGBA) *ui.Element {
	id := "sample/" + strconv.Itoa(i)
	disk := ui.Canvas(id+"/sample", label, nil).WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
		r := a.Bounds
		p.RaisedShadow(r, 31, 5, 3, 48)
		p.ShadeRounded(r, 31, func(u, v, d float64) color.NRGBA {
			shine := max(0, 1-math.Hypot(u-.30, v-.24)/.56) * .53
			lit := func(c uint8) uint8 { return c + uint8(float64(255-c)*shine) }
			return color.NRGBA{R: lit(value.R), G: lit(value.G), B: lit(value.B), A: 255}
		})
		return true
	}, false).Width(62).Height(62)
	return ui.Column(id, disk, ui.Row(id+"/line", ui.Label(id+"/name", label)).BoxLayout(ui.BoxLayout{Justify: ui.BoxCenter})).
		Width(80).Gap(10).BoxLayout(ui.BoxLayout{AlignItems: ui.BoxCenter})
}

func displayExamples() map[string]func(c.Theme) *ui.Element {
	saved, tag, marked := false, true, false
	page, slide, sortBy := 2, 0, 0
	sections := map[string]bool{}
	breadcrumb := 2
	dialogOpen, sheetOpen, drawerOpen, popoverOpen := false, false, false, false
	automatic, sync := true, true
	name, rename := ui.NewTextBuffer("Lin"), ui.NewTextBuffer("")
	collection := "重命名"
	density := "regular"
	menu := &c.DropdownState{}
	commands := &c.CommandState{}
	selected := "打开作品集"
	notifications := &ui.ToastManager{}
	scroll := &ui.ScrollState{}
	bookmark := lucide.Must("bookmark")
	filledBookmark, star := displaySolid("bookmark"), displaySolid("star")
	center := ui.BoxLayout{AlignItems: ui.BoxCenter, Justify: ui.BoxCenter}

	return map[string]func(c.Theme) *ui.Element{
		"Card": func(t c.Theme) *ui.Element {
			glyph := ui.IconSource(bookmark)
			if saved {
				glyph = filledBookmark
			}
			info := ui.Column("class/info",
				ui.Text("class/name", "拉坯体验课").FontSize(16).FontWeight(600),
				ui.Text("class/time", "周二 · 14:00").FontSize(12).TextColor(t.Palette().Muted),
			).Gap(5).Grow(1)
			save := t.IconButton("class/bookmark", "收藏", glyph, func() { saved = !saved }, c.ButtonOptions{Selected: saved})
			return t.Card("class", "", ui.Row("class/row", info, save).Gap(20).BoxLayout(center)).CornerRadius(20).Width(290)
		},
		"Avatar": func(t c.Theme) *ui.Element { return t.Avatar("lin", "Lin Tao", nil, c.AvatarOptions{Size: 72}) },
		"AvatarGroup": func(t c.Theme) *ui.Element {
			return t.AvatarGroup("team", []ui.AvatarMember{{Name: "Lin"}, {Name: "Yue"}, {Name: "Ren"}, {Name: "Bo"}, {Name: "Max"}}, c.AvatarGroupOptions{Limit: 3})
		},
		"Badge": func(t c.Theme) *ui.Element { return t.Badge("featured", "精选", c.BadgeOptions{Icon: star}) },
		"Chip": func(t c.Theme) *ui.Element {
			if tag {
				return t.Chip("tag", "手作", func() { tag = false }, "移除标签")
			}
			return t.Button("add-tag", "添加标签", func() { tag = true }, c.ButtonOptions{Size: c.Small})
		},
		"Kbd": func(t c.Theme) *ui.Element {
			return ui.Row("shortcut", t.Kbd("command", "⌘"), t.Kbd("shortcut/k", "K")).Gap(6)
		},
		"Progress":     func(t c.Theme) *ui.Element { return t.Progress("upload", "上传", 68) },
		"ProgressRing": func(t c.Theme) *ui.Element { return t.ProgressRing("storage", "存储", 72) },
		"Spinner":      func(t c.Theme) *ui.Element { return t.Spinner("loading", "加载中").Width(35).Height(35) },
		"Skeleton": func(t c.Theme) *ui.Element {
			return ui.Column("placeholder", t.Skeleton("line1"), t.Skeleton("line2").Width(110.5)).Width(170).Gap(10)
		},
		"Separator": func(t c.Theme) *ui.Element {
			return ui.Row("places", ui.Label("studio", "工作室"), t.Separator("seam", true), ui.Label("gallery", "展厅")).Gap(12).BoxLayout(center)
		},
		"Carousel": func(t c.Theme) *ui.Element {
			return t.Carousel("glazes", "釉色样片", slide, []*ui.Element{
				displayGlaze(0, "青瓷", color.NRGBA{R: 145, G: 171, B: 162, A: 255}),
				displayGlaze(1, "雪白", color.NRGBA{R: 245, G: 239, B: 229, A: 255}),
				displayGlaze(2, "栗棕", color.NRGBA{R: 159, G: 112, B: 96, A: 255}),
			}, func(i int) { slide = i }, c.PageLabels{Previous: "上一个", Next: "下一个"}).Width(220)
		},
		"Table": func(t c.Theme) *ui.Element {
			return t.Table("sizes", scroll, []string{"器物", "口径"}, [][]string{{"茶盏", "8 cm"}, {"浅盘", "21 cm"}}).Width(210).Label("作品尺寸")
		},
		"Collapsible": func(t c.Theme) *ui.Element {
			return t.Collapsible("mark", "款识", marked, func(v bool) { marked = v }, ui.Text("mark/text", "底部刻有「素瓷」二字。")).Width(210)
		},
		"Accordion": func(t c.Theme) *ui.Element {
			return t.Accordion("opening", []ui.AccordionItem{
				{ID: "hours", Title: "开放时间", Content: ui.Text("hours/text", "周二至周日 10:00–18:00")},
				{ID: "location", Title: "展厅位置", Content: ui.Text("location/text", "工作室二层，沿楼梯向右。")},
			}, sections, false, func(next map[string]bool) { sections = next }).Width(235)
		},
		"Alert": func(t c.Theme) *ui.Element {
			return t.Alert("import", "导入完成", "已将 12 张照片添加到作品集。")
		},
		"Empty": func(t c.Theme) *ui.Element {
			return t.Empty("favorites", "暂无收藏", "点作品旁的书签即可收藏。", bookmark)
		},
		"AspectRatio": func(t c.Theme) *ui.Element {
			return t.Surface("ratio/panel", t.AspectRatio("ratio", 16./9,
				ui.Row("ratio/line", ui.Label("ratio/text", "16 : 9")).BoxLayout(center))).Width(185)
		},
		"Breadcrumb": func(t c.Theme) *ui.Element {
			items := []ui.NavigationItem{{ID: "library", Label: "组件库"}, {ID: "button", Label: "按钮"}, {ID: "preview", Label: "预览"}}
			for i := range items {
				items[i].Action = func() {
					if i == breadcrumb {
						breadcrumb = 2
					} else {
						breadcrumb = i
					}
				}
			}
			return t.Breadcrumb("crumbs", items[:breadcrumb+1]).Label("面包屑")
		},
		"Pagination": func(t c.Theme) *ui.Element {
			return t.Pagination("pages", page, 9, func(n int) { page = n }, c.PageLabels{Previous: "上一页", Next: "下一页"}).Label("分页")
		},
		"Steps": func(t c.Theme) *ui.Element { return t.Steps("steps", []string{"选片", "编辑", "发布"}, 1) },
		"DropdownMenu": func(t c.Theme) *ui.Element {
			labels := []string{"按名称排序", "最近修改"}
			return t.DropdownMenu("sort", labels[sortBy]+"  ﹀", menu, []c.Action{
				{Label: labels[0], Icon: lucide.Must("arrow-down-a-z"), OnSelect: func() { sortBy = 0 }},
				{Label: labels[1], Icon: lucide.Must("clock-3"), OnSelect: func() { sortBy = 1 }},
			})
		},
		"Dialog": func(t c.Theme) *ui.Element {
			trigger := t.Button("rename/open", collection, func() { dialogOpen = true }, c.ButtonOptions{Icon: lucide.Must("pencil")})
			save := func() {
				if v := strings.TrimSpace(rename.String()); v != "" && len([]rune(v)) <= 12 {
					collection = v
					dialogOpen = false
				}
			}
			dialog := t.Dialog("rename", "重命名", dialogOpen, func() { dialogOpen = false },
				ui.Text("rename/description", "给这组作品起一个新名字。").FontSize(15),
				t.Input("rename/input", "作品集名称", rename, c.InputOptions{Placeholder: "作品集名称"}).Width(0).OnSubmit(save),
				t.Button("rename/save", "保存", save, c.ButtonOptions{Variant: c.Primary}),
			).AutoFocus("rename/input")
			return ui.Row("rename/demo", trigger, dialog)
		},
		"Popover": func(t c.Theme) *ui.Element {
			trigger := t.Button("brightness/open", "显示", func() { popoverOpen = !popoverOpen }).OnKey(func(ev ui.KeyEvent) bool {
				if ev.Key == "Down" {
					popoverOpen = true
					return true
				}
				return false
			})
			panel := t.Popover("brightness", trigger.ID(), popoverOpen, func() { popoverOpen = false },
				ui.Row("brightness/row", ui.Label("brightness/label", "自动亮度"), t.Switch("brightness/switch", "", automatic, func(v bool) { automatic = v }).Width(44).Label("自动亮度")).Gap(14).BoxLayout(center))
			return ui.Row("brightness/demo", trigger, panel)
		},
		"Sheet": func(t c.Theme) *ui.Element {
			trigger := t.Button("settings/open", "设置", func() { sheetOpen = true }, c.ButtonOptions{Icon: lucide.Settings()})
			sheet := t.Sheet("settings", "设置", sheetOpen, ui.Right, func() { sheetOpen = false },
				t.Field("name", "姓名", t.Input("settings/name", "姓名", name).Width(0), "", ""),
				ui.Row("settings/sync-row", ui.Label("settings/sync-label", "同步文件").Grow(1), t.Switch("settings/sync", "", sync, func(v bool) { sync = v }).Width(44).Label("同步文件")).BoxLayout(center))
			return ui.Row("settings/demo", trigger, sheet)
		},
		"Drawer": func(t c.Theme) *ui.Element {
			options := []c.Choice{{Value: "compact", Label: "紧凑"}, {Value: "regular", Label: "标准"}, {Value: "relaxed", Label: "宽松"}}
			label := ""
			for _, o := range options {
				if o.Value == density {
					label = o.Label
				}
			}
			trigger := t.Button("density/open", label+"  ﹀", func() { drawerOpen = true })
			drawer := t.Drawer("density", "行间距", drawerOpen, func() { drawerOpen = false },
				t.SegmentedControl("density/choice", options, density, func(v string) { density = v; drawerOpen = false }))
			return ui.Row("density/demo", trigger, drawer)
		},
		"Tooltip": func(t c.Theme) *ui.Element {
			trigger := ui.Icon("more/open", "更多选项", lucide.Must("ellipsis"), ui.IconOptions{Size: 32}).
				OnKey(func(ui.KeyEvent) bool { return false })
			return ui.Row("more/demo", trigger, t.Tooltip("more", trigger.ID(), "更多选项"))
		},
		"Toast": func(t c.Theme) *ui.Element {
			trigger := t.Button("notify/open", "显示提示", func() {
				notifications.Add(ui.ToastOptions{ID: "saved", Title: "已收藏作品", Duration: 4 * time.Second})
			})
			return ui.Row("notify/demo", trigger, t.Toast("notify", notifications))
		},
		"Command": func(t c.Theme) *ui.Element {
			trigger := t.Button("collection/open", selected, func() { commands.Open = true })
			items := []c.Action{}
			for _, name := range []string{"冬季展", "白瓷", "茶器", "工作室日常"} {
				items = append(items, c.Action{Label: name, OnSelect: func() { selected = name }})
			}
			palette := t.Command("collection", "作品集", commands, items, c.CommandOptions{Placeholder: "搜索作品集…", Empty: "未找到作品集"})
			return ui.Row("collection/demo", trigger, palette)
		},
	}
}
