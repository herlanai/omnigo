// Command ceraui-gallery previews the native controls, or renders the complete
// catalog offscreen when invoked with -out.
package main

import (
	_ "embed"
	"flag"
	"fmt"
	"log"
	"maps"
	"strings"

	"github.com/herlanai/omnigo"
	ui "github.com/herlanai/omnigo/omniui/baseui"
	c "github.com/herlanai/omnigo/omniui/ceraui"
	"github.com/herlanai/omnigo/omniui/icon/lucide"
)

//go:embed assets/app-icon.png
var appIcon []byte

const product = "Cera UI"

type gallery struct {
	theme    c.Theme
	demos    map[string]func(c.Theme) *ui.Element
	selected int
	filter   *ui.TextBuffer
	scroll   ui.ScrollState
}

func newGallery() *gallery {
	examples := controlExamples()
	maps.Copy(examples, fieldExamples())
	maps.Copy(examples, displayExamples())
	maps.Copy(examples, dataExamples())
	return &gallery{demos: examples, theme: c.CeraProvider(false, c.Ivory, c.Raised), filter: ui.NewTextBuffer("")}
}

func (g *gallery) toolbar() *ui.Element {
	t := g.theme
	glazes := []c.Glaze{c.Ivory, c.Celadon, c.Mist, c.Rose, c.Lilac}
	names := []string{"象牙白", "青瓷", "雾蓝", "胭脂", "丁香"}
	var swatches []*ui.Element
	for i, v := range glazes {
		sample := t
		sample.Glaze = v
		var button *ui.Element
		click := func() { g.theme.Glaze = v }
		if t.Glaze == v {
			button = sample.IconButton("glaze/"+string(v), names[i], lucide.Check(), click, c.ButtonOptions{Size: c.Small}).Checked(true)
		} else {
			button = sample.Button("glaze/"+string(v), "", click, c.ButtonOptions{Size: c.Small}).Label(names[i]).Width(34)
		}
		swatches = append(swatches, button, ui.Tooltip("tip/"+string(v), button.ID(), names[i]))
	}
	mode := "moon"
	if t.Dark {
		mode = "sun"
	}
	return ui.Row("toolbar",
		ui.Heading("brand", product, 2).Width(144),
		ui.Text("total", fmt.Sprintf("%d 个组件", len(catalog))).Muted(true).FontSize(13).Grow(1),
		ui.Row("swatches", swatches...).Gap(11).Label("釉色"),
		t.SegmentedControl("depth", []c.Choice{{Value: "raised", Label: "浮起"}, {Value: "inset", Label: "内凹"}, {Value: "flat", Label: "平面"}}, string(t.Finish), func(value string) { g.theme.Finish = c.Finish(value) }).Width(226),
		t.IconButton("mode", "切换明暗模式", lucide.Must(mode), func() { g.theme.Dark = !g.theme.Dark })).Height(48).Gap(22).BoxLayout(ui.BoxLayout{AlignItems: ui.BoxCenter})
}
func (g *gallery) sidebar() *ui.Element {
	t := g.theme
	query := strings.ToLower(strings.TrimSpace(g.filter.String()))
	var links []*ui.Element
	for i, item := range catalog {
		if !strings.Contains(strings.ToLower(item.label+" "+item.name+" "+item.category), query) {
			continue
		}
		o := c.ButtonOptions{Variant: c.Ghost, Size: c.Small}
		if g.selected == i {
			o.Variant = c.Default
		}
		button := t.Button("link/"+item.name, item.label+"   "+item.name, func() { g.selected = i }, o).Height(37).Description(item.category)
		if g.selected != i {
			button.TextColor(t.Palette().Muted)
		}
		links = append(links, button)
	}
	if len(links) == 0 {
		links = append(links, ui.Text("no-matches", "没有匹配的组件").Muted(true))
	}
	search := t.SearchInput("filter", "搜索组件", g.filter, c.InputOptions{Placeholder: "搜索组件", OnChange: func(string) { g.scroll.Y = 0 }}).Width(245)
	list := ui.ScrollArea("component-list", &g.scroll, links...).Padding(8).Gap(5).Grow(1).Scrollbars(true, false).BoxLayout(ui.BoxLayout{FlexBasisZero: true})
	return ui.Column("sidebar", search, list).Gap(12).Width(245).BoxLayout(ui.BoxLayout{FillHeight: true})
}
func (g *gallery) preview() *ui.Element {
	item, t := catalog[g.selected], g.theme
	nav := func(name, label string, step int) *ui.Element {
		return t.IconButton("preview/"+name, label, lucide.Must(name), func() {
			g.selected = (g.selected + len(catalog) + step) % len(catalog)
			g.scroll.Y = max(0, float64(g.selected-5)*42)
		}, c.ButtonOptions{Size: c.Small})
	}
	bar := ui.Row("preview/top", ui.Heading("preview/title", item.label, 3), ui.Text("preview/name", item.name).Muted(true).Grow(1),
		ui.Text("preview/page", fmt.Sprintf("%02d / %d", g.selected+1, len(catalog))).Muted(true).FontSize(13),
		nav("arrow-left", "上一个组件", -1), nav("arrow-right", "下一个组件", 1)).Gap(13).Height(40).BoxLayout(ui.BoxLayout{AlignItems: ui.BoxCenter})
	demo := g.demos[item.name](t)
	stage := ui.Row("preview/stage", demo).Width(640).Grow(1).BoxLayout(ui.BoxLayout{AlignItems: ui.BoxCenter, Justify: ui.BoxCenter, FlexBasisZero: true})
	plate := t
	plate.Finish = c.Raised
	return plate.Surface("preview", bar, stage).Grow(1).Padding(26).Gap(10).BoxLayout(ui.BoxLayout{AlignItems: ui.BoxCenter, FillHeight: true})
}
func (g *gallery) view() *ui.Element {
	return ui.Column("workspace", g.toolbar(), ui.Row("panes", g.sidebar(), g.preview()).Grow(1).Gap(28).BoxLayout(ui.BoxLayout{FlexBasisZero: true})).Padding(26).Gap(20)
}
func main() {
	out := flag.String("out", "", "render all controls and the studio reference scene into a directory")
	scale := flag.Float64("scale", 1, "pixels per DIP for offscreen renders")
	flag.Parse()
	if *out != "" {
		if err := renderCatalog(*out, *scale); err != nil {
			log.Fatal(err)
		}
		return
	}
	err := omnigo.Run(omnigo.Options{Icon: appIcon, GoWindow: func(env omnigo.WindowEnvironment) (omnigo.ContentWindowOptions, error) {
		g := newGallery()
		var last c.Theme
		var mounted *ui.Surface
		return omnigo.ContentWindowOptions{Title: product, Width: 1120, Height: 800, MinWidth: 1024, MinHeight: 736, View: g.view,
			BeforeRender: func(s *ui.Surface) error {
				if mounted != s || last != g.theme {
					if err := s.SetTheme(g.theme.Base()); err != nil {
						return err
					}
					mounted, last = s, g.theme
				}
				return nil
			},
		}, nil
	}})
	if err != nil {
		log.Fatal(err)
	}
}
