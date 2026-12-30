package liquidclass

import (
	"image"
	"image/color"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

// Layout containers provide a scoped finish for unstyled descendants. They
// remain transparent, so nested grids do not each blur the same backdrop.
func Row(id string, children ...*ui.Element) *ui.Element {
	return Frost(ui.Row(id, children...).Gap(10))
}
func Column(id string, children ...*ui.Element) *ui.Element {
	return Frost(ui.Column(id, children...).Gap(12))
}
func Direction(id string, direction ui.LayoutDirection, children ...*ui.Element) *ui.Element {
	return Frost(ui.Direction(id, direction, children...))
}
func Grid(id string, columns int, gap float64, children ...*ui.Element) *ui.Element {
	return Frost(ui.Grid(id, columns, gap, children...))
}
func TrackGrid(id string, options ui.GridOptions, cells ...ui.GridCell) *ui.Element {
	return Frost(ui.TrackGrid(id, options, cells...))
}
func CardHeader(id string, children ...*ui.Element) *ui.Element {
	return Column(id, children...).Gap(5)
}
func CardContent(id string, children ...*ui.Element) *ui.Element {
	return Column(id, children...).Gap(14)
}
func CardFooter(id string, children ...*ui.Element) *ui.Element {
	return Row(id, children...).BoxLayout(ui.BoxLayout{AlignItems: ui.BoxCenter})
}
func CardTitle(id, title string) *ui.Element {
	return ui.CardTitle(id, title).FontSize(18).FontWeight(600)
}
func CardDescription(id, text string) *ui.Element {
	return ui.CardDescription(id, text).FontSize(14).Muted(true).Wrap(true)
}
func Heading(id, text string, level int) *ui.Element {
	return ui.Heading(id, text, level).FontWeight(600)
}
func Label(id, text string) *ui.Element { return ui.Label(id, text).FontWeight(600) }
func Text(id, text string) *ui.Element  { return ui.Text(id, text).FontSize(15) }

// Content primitives preserve the caller's pixels, tint and drawing callbacks.
func Icon(id, label string, source ui.IconSource, o ui.IconOptions) *ui.Element {
	return ui.Icon(id, label, source, o)
}
func Image(id, label string, source image.Image, o ui.ImageOptions) *ui.Element {
	return ui.Image(id, label, source, o)
}
func Canvas(id, label string, paint func(*ui.Painter, ui.Rect)) *ui.Element {
	return ui.Canvas(id, label, paint)
}
func Timeline(id string, state *ui.AnimationTimeline, paint func(*ui.Painter, ui.Rect, float64)) *ui.Element {
	return ui.Timeline(id, state, paint)
}

func ActionRow(id, label string, action func(), children ...*ui.Element) *ui.Element {
	return displayFrame(ui.ActionRow(id, label, action, children...).Padding(12).Gap(10).AnimateSurface(true), 18)
}
func MenuButton(id, label string, source ui.IconSource, action func()) *ui.Element {
	return Frost(ui.MenuButton(id, label, source, action).Height(38).CornerRadius(19))
}
func Menubar(id string, state *ui.MenubarState, menus []ui.MenubarMenu) *ui.Element {
	return choices(ui.Menubar(id, state, menus).Gap(4))
}
func NavigationMenu(id, value string, items []ui.NavigationItem) *ui.Element {
	return TabBar(id, value, items)
}
func UniformToolbar(id, label string, items []ui.ToolbarItem, vertical bool) *ui.Element {
	return ButtonGroup(id, label, items, vertical)
}
func Modal(id, title string, open bool, close func(), children ...*ui.Element) *ui.Element {
	return modalSurface(ui.Modal(id, title, open, close, children...))
}
func DropdownMenuAnchor(id string, anchor *ui.Element, state *ui.MenuState, items []ui.MenuItem) *ui.Element {
	return DropdownMenu(id, anchor, state, items)
}
func ContextMenuLazy(id string, anchor *ui.Element, state *ui.ContextMenuState, items func() []ui.MenuItem) *ui.Element {
	return choices(ui.ContextMenuLazy(id, anchor, state, items))
}
func Sonner(id string, manager *ui.ToastManager) *ui.Element {
	return NotificationViewport(id, manager, nil)
}
func NotificationViewport(id string, manager *ui.ToastManager, arrange func([]*ui.Element) []*ui.Element) *ui.Element {
	return ui.NotificationViewport(id, manager, func(cards []*ui.Element) []*ui.Element {
		for _, card := range cards {
			Frost(card.CornerRadius(20).Padding(14))
		}
		if arrange != nil {
			return arrange(cards)
		}
		return cards
	})
}

// Chart is the baseui data model adapter. The six standalone chart types
// have their own options and share the same theme palette.
func Chart(id string, labels []string, series []ui.ChartSeries, state *ui.ChartState, o ui.ChartOptions) *ui.Element {
	return displayFrame(ui.Chart(id, labels, series, state, o).Padding(16).Gap(12), 20)
}
func ChartContainer(id, label string, axes ui.ChartAxes, paint func(*ui.Painter, ui.Rect)) *ui.Element {
	return ui.ChartContainer(id, label, axes, paint).WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
		if a.Kind != ui.CustomKind {
			return false
		}
		finish{fill: milk(p.Theme()), radius: 16, shadow: 4}.draw(p, a.Bounds)
		return true
	}, true)
}
func ChartLegend(id string, labels []string, colors []color.NRGBA) *ui.Element {
	return displayFrame(ui.ChartLegend(id, labels, colors).Padding(10).Gap(14), 18)
}
func ChartTooltip(id, anchor, title string, open *bool, children ...*ui.Element) *ui.Element {
	return floating(ui.ChartTooltip(id, anchor, title, open, children...)).Padding(12)
}
