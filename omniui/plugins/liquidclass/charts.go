package liquidclass

import (
	"fmt"
	"image/color"
	"math"
	"slices"
	"strconv"
	"strings"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

// ChartState belongs to one chart. Its zero value shows all series and no readout.
type ChartState struct {
	cursor   int
	hidden   map[int]bool
	hovering bool
	x, y     float64
}

// Selected returns the inspected zero-based category or slice index, or -1.
func (s *ChartState) Selected() int { return s.cursor - 1 }

// Visible reports whether the series at the original index is enabled in the legend.
func (s *ChartState) Visible(i int) bool { return !s.hidden[i] }

type ChartSeries = ui.ChartSeries

type ChartSlice struct {
	Label string
	Value float64
	Color color.NRGBA
}

type ChartCurve uint8

const (
	Smooth ChartCurve = iota
	Linear
	Step
)

// ChartOptions configures a framed chart. The default plot height is 176 DIP.
// Max sets the radial goal (default 100) or radar scale (default automatic).
// InnerRadius sets the pie hole fraction. Nil uses .68 and zero makes a solid pie.
type ChartOptions struct {
	Title, EmptyText, CenterLabel string
	Height, Max                   float64
	InnerRadius                   *float64
	Curve                         ChartCurve
	HideLegend, Stacked           bool
	FormatValue                   func(float64) string
	OnSelect                      func(int)
}

func AreaChart(id string, state *ChartState, labels []string, series []ChartSeries, o ChartOptions) *ui.Element {
	return chartFrame(id, state, areaPlot, labels, series, nil, o)
}
func LineChart(id string, state *ChartState, labels []string, series []ChartSeries, o ChartOptions) *ui.Element {
	return chartFrame(id, state, linePlot, labels, series, nil, o)
}
func BarChart(id string, state *ChartState, labels []string, series []ChartSeries, o ChartOptions) *ui.Element {
	return chartFrame(id, state, barPlot, labels, series, nil, o)
}
func RadarChart(id string, state *ChartState, labels []string, series []ChartSeries, o ChartOptions) *ui.Element {
	return chartFrame(id, state, radarPlot, labels, series, nil, o)
}
func PieChart(id string, state *ChartState, slices []ChartSlice, o ChartOptions) *ui.Element {
	return chartFrame(id, state, piePlot, nil, nil, slices, o)
}
func RadialChart(id string, state *ChartState, slices []ChartSlice, o ChartOptions) *ui.Element {
	return chartFrame(id, state, radialPlot, nil, nil, slices, o)
}

type plotKind uint8

const (
	areaPlot plotKind = iota
	linePlot
	barPlot
	radarPlot
	piePlot
	radialPlot
)

type chartPlot struct {
	ChartOptions
	kind        plotKind
	state       *ChartState
	labels      []string
	series      []ChartSeries
	visible     []int
	slices      []ChartSlice
	stops       []float64
	hole, total float64
}

func chartNumber(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return v
}

func chartInk(p *ui.Painter, i int, override color.NRGBA) color.NRGBA {
	if override.A != 0 {
		return override
	}
	colors := [...]uint32{0x336aec, 0x9857e0, 0xec7141, 0x009c88, 0xd64778, 0xa28a20}
	if darkTheme(p.Theme()) {
		colors = [...]uint32{0x64ebff, 0xd2adff, 0xffb58c, 0x68ffd3, 0xff95bd, 0xffec94}
	}
	return rgb(colors[i%len(colors)])
}

func (c *chartPlot) seriesInk(p *ui.Painter, i int) color.NRGBA {
	idx := i
	if c.kind == linePlot {
		switch i {
		case 1:
			idx = 2
		case 2:
			idx = 1
		}
	}
	return chartInk(p, idx, c.series[i].Color)
}

func chartFrame(id string, s *ChartState, kind plotKind, labels []string, series []ChartSeries, data []ChartSlice, o ChartOptions) *ui.Element {
	if s == nil || o.Curve > Step {
		panic("liquidclass: invalid chart")
	}
	if o.FormatValue == nil {
		o.FormatValue = func(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
	}
	if o.Height == 0 {
		o.Height = 176
	}
	o.Height = max(96, min(chartNumber(o.Height), 1000))
	if o.EmptyText == "" {
		o.EmptyText = "No data"
	}
	if o.CenterLabel == "" {
		o.CenterLabel = "Total"
	}
	o.Max = max(0, chartNumber(o.Max))
	c := &chartPlot{kind: kind, state: s, ChartOptions: o, labels: slices.Clone(labels), series: slices.Clone(series), slices: slices.Clone(data), hole: .68}
	if o.InnerRadius != nil {
		c.hole = max(0, min(.88, chartNumber(*o.InnerRadius)))
	}

	count := len(labels)
	if kind == radialPlot || kind == piePlot {
		if c.Max == 0 {
			c.Max = 100
		}
		count = len(data)
		var peak float64
		for i, d := range data {
			c.slices[i].Value = max(0, chartNumber(d.Value))
			peak = max(peak, c.slices[i].Value)
		}
		if kind == piePlot && peak == 0 {
			count = 0
		}
		if kind == piePlot && count > 0 {
			// Accumulate normalized weights so a sum outside float64 still has meaningful angles.
			var sum float64
			for _, d := range c.slices {
				sum += d.Value / peak
				c.total = min(math.MaxFloat64, c.total+d.Value)
				c.stops = append(c.stops, sum)
			}
			for i := range c.stops {
				c.stops[i] /= sum
			}
		}
	} else {
		hasValues := false
		for i := range s.hidden {
			if i >= len(series) {
				delete(s.hidden, i)
			}
		}
		for i, d := range series {
			c.series[i].Values = slices.Clone(d.Values[:min(count, len(d.Values))])
			if len(d.Values) > 0 {
				hasValues = true
			}
			if s.Visible(i) {
				c.visible = append(c.visible, i)
			}
		}
		if len(c.visible) == 0 && len(series) > 0 {
			clear(s.hidden)
			for i := range series {
				c.visible = append(c.visible, i)
			}
		}
		if !hasValues || (kind == radarPlot && count < 3) {
			count = 0
		}
	}
	if s.cursor > count {
		s.cursor = 0
		s.hovering = false
	}
	var body []*ui.Element
	if o.Title != "" {
		body = append(body, ui.Text(id+"/title", o.Title).Height(22).FontSize(15).FontWeight(600))
	}
	if count == 0 {
		body = append(body, ui.Canvas(id+"/empty", o.EmptyText, func(p *ui.Painter, r ui.Rect) { p.CenteredText(r, o.EmptyText, p.Theme().MutedText) }).Height(o.Height).Role("note"))
	} else {
		body = append(body, c.canvas(id+"/plot", count))
		if !o.HideLegend {
			body = append(body, c.legend(id+"/legend"))
		}
	}
	return Card(id, body...).Padding(14).Gap(12).CornerRadius(24).Label(o.Title)
}

func (c *chartPlot) value(series, index int) float64 {
	d := c.series[series].Values
	if index >= len(d) {
		return 0
	}
	return chartNumber(d[index])
}

func (c *chartPlot) legend(id string) *ui.Element {
	var items []*ui.Element
	for i := 0; i < max(len(c.series), len(c.slices)); i++ {
		var name string
		var ink color.NRGBA
		if len(c.series) > 0 {
			name, ink = c.series[i].Label, c.series[i].Color
		} else {
			name, ink = c.slices[i].Label, c.slices[i].Color
		}
		key := id + "/" + strconv.Itoa(i)
		visible := len(c.slices) > 0 || c.state.Visible(i)
		dot := ui.Canvas(key+"/dot", name, func(p *ui.Painter, r ui.Rect) {
			col := chartInk(p, i, ink)
			if len(c.series) > 0 {
				col = c.seriesInk(p, i)
			}
			if !visible {
				col.A = 80
			}
			p.RaisedShadow(r, 4.5, 1.5, 1, 26)
			p.Fill(r, col, 4.5)
		}).Width(9).Height(9).WithSurfacePainter(paint, false)
		label := ui.Text(key+"/text", name).FontSize(12).Muted(!visible)
		button := ui.Row(key, dot, label).Gap(6).Height(27).BoxLayout(ui.BoxLayout{AlignItems: ui.BoxCenter})
		if len(c.series) > 1 {
			s := c.state
			button.Role("togglebutton").Label(name).Checked(visible).Disabled(visible && len(c.visible) == 1).OnActivate(func() {
				if s.hidden[i] {
					delete(s.hidden, i)
					return
				}
				if len(s.hidden) >= len(c.series)-1 {
					return
				}
				if s.hidden == nil {
					s.hidden = make(map[int]bool)
				}
				s.hidden[i] = true
			})
		}
		items = append(items, button)
	}
	return ui.Row(id, items...).Gap(15).BoxLayout(ui.BoxLayout{Justify: ui.BoxCenter, AlignItems: ui.BoxCenter})
}

func (c *chartPlot) canvas(id string, count int) *ui.Element {
	s := c.state
	update := func(index int) {
		index = max(-1, min(count-1, index))
		if s.Selected() == index {
			return
		}
		s.cursor = index + 1
		if c.OnSelect != nil {
			c.OnSelect(index)
		}
	}
	name := c.Title
	if name == "" {
		name = "Chart"
	}
	plot := ui.Canvas(id, name, func(p *ui.Painter, r ui.Rect) {
		if r.W < 4 || r.H < 4 {
			return
		}
		focus := s.Selected()
		if focus >= count {
			focus = -1
		}
		switch c.kind {
		case piePlot, radialPlot:
			c.drawRings(p, r, focus)
		case radarPlot:
			c.drawRadar(p, r, focus)
		default:
			c.drawXY(p, r, focus)
		}
		if focus >= 0 {
			c.drawTip(p, r, focus)
		}
	}).Height(c.Height).WithSurfacePainter(paint, false).SpinValue(max(1, s.cursor), 1, count)
	caption, rows := c.readout(max(0, s.Selected()))
	plot.Description(strings.Join(append([]string{caption}, rows...), " · "))
	return plot.OnKey(func(e ui.KeyEvent) bool {
		switch e.Key {
		case "Home":
			update(0)
		case "End":
			update(count - 1)
		case "Left", "Down":
			update(max(0, s.Selected()-1))
		case "Right", "Up":
			update(s.Selected() + 1)
		case "Escape":
			update(-1)
		default:
			return false
		}
		return true
	}).OnBlur(func() { s.cursor = 0 }).OnPointer(func(e ui.PointerEvent, r ui.Rect) {
		switch e.Kind {
		case "down":
			update(c.hit(e.X, e.Y, r))
		case "cancel":
			s.cursor = 0
		}
	}).OnHover(func(e ui.PointerEvent, r ui.Rect) {
		if e.Kind == "move" {
			if !s.hovering || s.x != e.X || s.y != e.Y {
				update(c.hit(e.X, e.Y, r))
			}
			s.hovering, s.x, s.y = true, e.X, e.Y
		} else if s.hovering {
			s.hovering = false
			if e.Kind == "cancel" {
				s.cursor = 0
			} else {
				update(-1)
			}
		}
	})
}

func (c *chartPlot) readout(i int) (string, []string) {
	if len(c.slices) > 0 {
		d := c.slices[i]
		value := c.FormatValue(d.Value)
		if c.kind == radialPlot {
			value += " / " + c.FormatValue(c.Max)
		} else {
			value += fmt.Sprintf("  (%.1f%%)", 100*c.fraction(i))
		}
		return d.Label, []string{value}
	}
	var rows []string
	for _, j := range c.visible {
		rows = append(rows, c.series[j].Label+"   "+c.FormatValue(c.value(j, i)))
	}
	return c.labels[i], rows
}

func (c *chartPlot) drawTip(p *ui.Painter, r ui.Rect, i int) {
	title, rows := c.readout(i)
	p.WithFont(12, 500, func(q *ui.Painter) {
		width := q.TextWidth(title) + 28
		for _, v := range rows {
			width = max(width, q.TextWidth(v)+40)
		}
		width = min(width, r.W-4)
		tip := ui.Rect{X: r.X + 2, Y: r.Y + 3, W: width, H: min(r.H-6, 36+19*float64(len(rows)))}
		if len(c.labels) > 0 && i < len(c.labels)/2 {
			tip.X = r.X + r.W - 2 - width
		}
		finish{fill: alpha(p.Theme().Surface, 232), shadow: 4, radius: 14}.draw(q, tip)
		q = q.Clipped(tip)
		q.Text(tip.X+12, tip.Y+20, title, p.Theme().Text)
		for j, v := range rows {
			col := color.NRGBA{}
			if len(c.slices) > 0 {
				col = chartInk(p, i, c.slices[i].Color)
			} else {
				k := c.visible[j]
				col = c.seriesInk(p, k)
			}
			y := tip.Y + 39 + 19*float64(j)
			q.Fill(ui.Rect{X: tip.X + 12, Y: y - 8, W: 8, H: 8}, col, 4)
			q.Text(tip.X+26, y, v, p.Theme().Text)
		}
	})
}
