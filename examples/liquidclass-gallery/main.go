// LiquidClass Gallery opens native controls or exports them to PNGs with -out.
package main

import (
	_ "embed"
	"flag"
	"fmt"
	"image"
	"image/color"
	"log"
	"math"
	"strings"

	"github.com/herlanai/omnigo"
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/icon/lucide"
	lc "github.com/herlanai/omnigo/omniui/plugins/liquidclass"
)

//go:embed assets/app-icon.png
var appIcon []byte

const (
	product   = "LiquidClass"
	width     = 1320
	height    = 850
	minWidth  = 1200
	minHeight = 750
)

type gallery struct {
	dark, aurora         bool
	selected, page       int
	gridScroll           ui.ScrollState
	filter               *ui.TextBuffer
	scroll               ui.ScrollState
	controls             controlsDemo
	data                 dataDemo
	display              displayDemo
	overlays             overlayDemo
	wallpaper            *image.RGBA
	lastDark, lastAurora bool
}

func newGallery() *gallery {
	g := &gallery{selected: -1, filter: ui.NewTextBuffer(""), controls: initialControls()}
	g.filter.OnChange = func(string) { g.scroll.Y = 0 }
	return g
}

func (g *gallery) demo(name string) *ui.Element {
	for _, build := range []func(string) *ui.Element{g.controls.view, g.display.view, g.data.view, g.overlays.view} {
		if e := build(name); e != nil {
			return e
		}
	}
	panic("missing example for " + name)
}

func centered(id string, els ...*ui.Element) *ui.Element {
	return ui.Row(id, els...).Gap(12).BoxLayout(ui.BoxLayout{AlignItems: ui.BoxCenter, Justify: ui.BoxCenter})
}
func (g *gallery) background(p *ui.Painter, r ui.Rect) {
	w, h := int(math.Ceil(r.W)), int(math.Ceil(r.H))
	if w <= 0 || h <= 0 || w*h > 8_000_000 {
		return
	}
	if g.wallpaper == nil || g.wallpaper.Rect.Dx() != w || g.wallpaper.Rect.Dy() != h || g.lastAurora != g.aurora || g.lastDark != g.dark {
		g.lastAurora, g.lastDark = g.aurora, g.dark
		g.wallpaper = image.NewRGBA(image.Rect(0, 0, w, h))
		for y := range h {
			for x := range w {
				u, v := float64(x)/float64(w), float64(y)/float64(h)
				a := max(0, 1-4*(u-.04)*(u-.04)-2.5*(v-.28)*(v-.28))
				b := max(0, 1-2.6*(u-.91)*(u-.91)-2*(v-.94)*(v-.94))
				if g.aurora {
					a = .5 + .5*math.Cos(u*7+v*4)
					b = .5 + .5*math.Sin(v*6-u*3)
				}
				dot := 0.
				if x%16 == 8 && y%16 == 8 {
					dot = 16
				}
				k := 1.
				if g.aurora {
					k = 4
				}
				c := color.RGBA{uint8(244 - 6*k*a - 19*k*b - dot), uint8(245 - 11*k*a - 9*k*b - dot), uint8(249 - 2*a + 5*b - dot), 255}
				if g.dark {
					c = color.RGBA{uint8(19 + 14*k*a + 19*k*b + dot), uint8(24 + 13*k*a + 14*k*b + dot), uint8(41 + 19*k*a + 30*k*b + dot), 255}
				}
				g.wallpaper.SetRGBA(x, y, c)
			}
		}
	}
	p.Image(r, g.wallpaper, 0)
}

func (g *gallery) toolbar() *ui.Element {
	mode := "moon"
	if g.dark {
		mode = "sun"
	}
	material := lc.Button("background", "切换背景", func() { g.aurora = !g.aurora }).Variant(ui.Secondary).ButtonIcon(lucide.Must("image"), 17, 8).Height(38).FontSize(14)
	return centered("bar",
		ui.Heading("brand", product, 2).FontSize(23).FontWeight(700),
		ui.Text("drag", "Frosted  ·  轻磨砂").Muted(true).Grow(1).Height(42),
		material, lc.IconButton("mode", "切换明暗模式", lucide.Must(mode), func() { g.dark = !g.dark }).Width(38).Height(38),
	).Height(46).BoxLayout(ui.BoxLayout{PaddingSet: true, PaddingLeft: 78, PaddingRight: 4, AlignItems: ui.BoxCenter})
}
func displayName(name string) string {
	var b strings.Builder
	for i, c := range name {
		if i > 0 && c >= 'A' && c <= 'Z' && name[i-1] >= 'a' {
			b.WriteByte(' ')
		}
		b.WriteRune(c)
	}
	return b.String()
}
func (g *gallery) sidebar() *ui.Element {
	query := strings.ToLower(strings.TrimSpace(g.filter.String()))
	var links []*ui.Element
	for i, item := range catalog {
		if !strings.Contains(strings.ToLower(item.label+" "+item.name+" "+displayName(item.name)), query) {
			continue
		}
		if query == "" && (i == 0 || i == kitCount) {
			title := fmt.Sprintf("Liquid UI Kit    %d", kitCount)
			if i > 0 {
				title = fmt.Sprintf("OmniGo    %d", len(catalog)-kitCount)
			}
			links = append(links, ui.Label("section/"+item.name, title).FontSize(12).Height(34).Muted(true))
		}
		link := ui.MenuButton("link/"+item.name, displayName(item.name), lucide.Must(item.icon), func() { g.selected = i }).Height(36).Description(item.label)
		if i == g.selected {
			link.Variant(ui.Secondary).CornerRadius(18)
		}
		links = append(links, lc.Frost(link))
	}
	if len(links) == 0 {
		links = append(links, ui.Text("empty", "没有匹配的组件").Muted(true))
	}
	list := ui.ScrollArea("list", &g.scroll, links...).Padding(5).Gap(3).Grow(1).OverlayScrollbars(true).AutoHideScrollbars(true).BoxLayout(ui.BoxLayout{FlexBasisZero: true})
	search := lc.SearchInput("filter", "搜索组件", g.filter).Height(40)
	home := ui.MenuButton("home", "组件总览", lucide.Must("layout-grid"), func() { g.selected = -1; g.scroll.Y = 0; g.filter.Set("") })
	if g.selected < 0 {
		home.Variant(ui.Secondary).CornerRadius(20)
	}
	return lc.PanelWithMaterial("sidebar", lc.Thin, search, lc.Frost(home), list).Width(228).Gap(9).Padding(12).CornerRadius(28).BoxLayout(ui.BoxLayout{FillHeight: true})
}

func (g *gallery) tile(i int) *ui.Element {
	item := catalog[i]
	id := "tile/" + item.name
	demo := g.demo(item.name)
	if item.name == "SearchInput" {
		demo.Width(270).Height(50)
	}
	top := centered(id+"/bar", ui.Label(id+"/label", displayName(item.name)).FontSize(16).FontWeight(600).Grow(1),
		lc.IconButton(id+"/open", "查看"+item.label, lucide.Must("arrow-up-right"), func() { g.selected = i }).Variant(ui.Ghost).Width(28).Height(28)).BoxLayout(ui.BoxLayout{AlignItems: ui.BoxCenter, PaddingSet: true, PaddingLeft: 10, PaddingRight: 5})
	body := centered(id+"/body", demo).Grow(1).BoxLayout(ui.BoxLayout{FlexBasisZero: true, AlignItems: ui.BoxCenter, Justify: ui.BoxCenter})
	return lc.PanelWithMaterial(id, lc.Thin, top, body).Gap(0).Grow(1).BoxLayout(ui.BoxLayout{FillHeight: true, PaddingSet: true, PaddingLeft: 12, PaddingRight: 12, PaddingTop: 17, PaddingBottom: 20}).CornerRadius(26)
}

// Stop mounting off-page controls so hidden spinners, charts and players
// cannot drive redraws. The larger examples use a two-column grid.
const compactPages = 6

func pageCount() int { return compactPages + (len(catalog)-compactPages*9+3)/4 }

func (g *gallery) overview() *ui.Element {
	arrow := func(name, label string, delta int) *ui.Element {
		return lc.IconButton("overview/"+name, label, lucide.Must(name), func() {
			g.page = (g.page + delta + pageCount()) % pageCount()
			g.gridScroll.Y = 0
		}).Width(36).Height(36)
	}
	heading := centered("overview/top", ui.Heading("title", "组件总览", 1).FontSize(28),
		ui.Text("hint", fmt.Sprintf("%d 个组件", len(catalog))).Muted(true).Grow(1),
		ui.Text("grid/page", fmt.Sprintf("%02d  /  %d", g.page+1, pageCount())).Muted(true),
		arrow("arrow-left", "上一页", -1), arrow("arrow-right", "下一页", 1)).Height(46)
	start, cols := g.page*9, 3
	large := g.page >= compactPages
	if large {
		start, cols = compactPages*9+(g.page-compactPages)*4, 2
	}
	var rows []*ui.Element
	for y := range cols {
		var tiles []*ui.Element
		for x := range cols {
			if n := start + y*cols + x; n < len(catalog) {
				tiles = append(tiles, g.tile(n))
			}
		}
		if len(tiles) == 0 {
			break
		}
		row := ui.Row(fmt.Sprintf("row/%d", start+y*cols), tiles...).Gap(16)
		if large {
			row.Height(365)
		} else {
			row.Grow(1).BoxLayout(ui.BoxLayout{FlexBasisZero: true})
		}
		rows = append(rows, row)
	}
	if large {
		rows = []*ui.Element{ui.ScrollArea("grid/list", &g.gridScroll, rows...).Grow(1).Gap(16).
			BoxLayout(ui.BoxLayout{FlexBasisZero: true}).OverlayScrollbars(true).AutoHideScrollbars(true)}
	}
	return ui.Column("overview", append([]*ui.Element{heading}, rows...)...).Gap(16).Grow(1).BoxLayout(ui.BoxLayout{FillHeight: true})
}
func (g *gallery) workspace() *ui.Element {
	if g.selected < 0 {
		return g.overview()
	}
	item := catalog[g.selected]
	arrow := func(name, label string, delta int) *ui.Element {
		return lc.IconButton("go/"+name, label, lucide.Must(name), func() {
			g.selected = (g.selected + delta + len(catalog)) % len(catalog)
			g.filter.Set("")
			g.scroll.Y = max(0, float64(g.selected-5)*39)
		}).Height(38).Width(38)
	}
	heading := centered("detail/top", ui.Heading("title", item.name, 1).FontSize(27),
		ui.Label("subtitle", item.label).Muted(true).Grow(1),
		ui.Text("position", fmt.Sprintf("%02d  /  %d", g.selected+1, len(catalog))).Muted(true),
		arrow("arrow-left", "上一个组件", -1), arrow("arrow-right", "下一个组件", 1)).Height(46)
	return ui.Column("detail", heading, g.example(item.name)).Gap(16).Grow(1).BoxLayout(ui.BoxLayout{FillHeight: true})
}

func (g *gallery) example(name string) *ui.Element {
	e := stage(g.demo(name))
	// Reserve room below anchored panels even on the minimum-size canvas.
	bottom := map[string]float64{"DatePicker": 245, "ColorPicker": 240, "Combobox": 130, "Select": 90}[name]
	if bottom > 0 {
		e.BoxLayout(ui.BoxLayout{AlignItems: ui.BoxCenter, Justify: ui.BoxCenter, FlexBasisZero: true, PaddingSet: true, PaddingBottom: bottom})
	}
	return e
}

func stage(demo *ui.Element) *ui.Element {
	return ui.Column("stage", centered("example", demo).Width(620)).Grow(1).
		BoxLayout(ui.BoxLayout{AlignItems: ui.BoxCenter, Justify: ui.BoxCenter, FlexBasisZero: true})
}
func (g *gallery) view() *ui.Element {
	panes := ui.Row("panes", g.sidebar(), g.workspace()).Gap(24).Grow(1).BoxLayout(ui.BoxLayout{FlexBasisZero: true})
	return ui.Column("app", g.toolbar(), panes).Gap(17).BoxLayout(ui.BoxLayout{PaddingSet: true, PaddingLeft: 22, PaddingTop: 8, PaddingRight: 24, PaddingBottom: 24}).PaintSurface(g.background)
}

func main() {
	out := flag.String("out", "", "export light and dark control previews")
	scale := flag.Float64("scale", 1, "output pixels per DIP")
	tiles := flag.Bool("tiles", false, "export reference-sized catalog tiles only")
	overview := flag.Bool("overview", false, "export only the overview")
	flag.Parse()
	if *out != "" {
		if err := export(*out, *scale, *overview, *tiles); err != nil {
			log.Fatal(err)
		}
		return
	}
	err := omnigo.Run(omnigo.Options{Icon: appIcon, GoWindow: func(omnigo.WindowEnvironment) (omnigo.ContentWindowOptions, error) {
		g := newGallery()
		var last *ui.Surface
		var dark bool
		return omnigo.ContentWindowOptions{
			Title: product, Width: width, Height: height, MinWidth: minWidth, MinHeight: minHeight,
			TitleBarHidden: func() bool { return true }, WindowButtons: &omnigo.WindowButtonLayout{Left: 21, Top: 24, Spacing: 21}, DragRegion: "drag",
			View: g.view, BeforeRender: func(s *ui.Surface) error {
				if last != s || dark != g.dark {
					if err := s.SetTheme(lc.Theme(g.dark)); err != nil {
						return err
					}
					last, dark = s, g.dark
				}
				return nil
			},
		}, nil
	}})
	if err != nil {
		log.Fatal(err)
	}
}
