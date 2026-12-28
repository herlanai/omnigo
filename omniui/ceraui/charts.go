package ceraui

import (
	"fmt"
	"image/color"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

// ChartSeries and ChartSlice accept a zero Color to use the next mineral glaze.
type ChartSeries struct {
	Label  string
	Values []float64
	Color  color.NRGBA
}
type ChartSlice struct {
	Label string
	Value float64
	Color color.NRGBA
}

// ChartState is owned by one chart across mounts. Cursor is one-based, 0 hides
// inspection. Hidden is indexed by the original (unfiltered) series number.
type ChartState struct {
	Cursor int
	Hidden map[int]bool
}
type ChartOptions struct {
	Title, EmptyText string
	Height           float64
	HideLegend       bool
	FormatValue      func(float64) string
	Curve            string   // "smooth" (default), "linear" or "step"
	Stacked          bool     // BarChart only
	Max              float64  // RadarChart or RadialChart
	InnerRadius      *float64 // PieChart, defaults to 0.68; zero makes a solid pie
	CenterLabel      string
	LineColor        color.NRGBA // Sparkline
}

type chartModel struct {
	ChartOptions
	kind   string
	labels []string
	series []ChartSeries
	slices []ChartSlice
	state  *ChartState
	pal    Palette
	count  int
	total  float64
}

func chartFinite(v float64) float64 {
	if math.IsInf(v, 0) || math.IsNaN(v) {
		return 0
	}
	return v
}
func chartNumber(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
func chartShort(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n-1]) + "…"
}
func (t Theme) LineChart(id string, state *ChartState, labels []string, series []ChartSeries, o ChartOptions) *ui.Element {
	return t.chart(id, "line", state, labels, series, nil, o)
}
func (t Theme) AreaChart(id string, state *ChartState, labels []string, series []ChartSeries, o ChartOptions) *ui.Element {
	return t.chart(id, "area", state, labels, series, nil, o)
}
func (t Theme) BarChart(id string, state *ChartState, labels []string, series []ChartSeries, o ChartOptions) *ui.Element {
	return t.chart(id, "bar", state, labels, series, nil, o)
}
func (t Theme) RadarChart(id string, state *ChartState, labels []string, series []ChartSeries, o ChartOptions) *ui.Element {
	return t.chart(id, "radar", state, labels, series, nil, o)
}
func (t Theme) PieChart(id string, state *ChartState, data []ChartSlice, o ChartOptions) *ui.Element {
	return t.chart(id, "pie", state, nil, nil, data, o)
}
func (t Theme) RadialChart(id string, state *ChartState, data []ChartSlice, o ChartOptions) *ui.Element {
	return t.chart(id, "radial", state, nil, nil, data, o)
}
func (t Theme) Sparkline(id string, state *ChartState, values []float64, labels []string, o ChartOptions) *ui.Element {
	names := make([]string, len(values))
	for i := range names {
		if i < len(labels) {
			names[i] = labels[i]
		} else {
			names[i] = strconv.Itoa(i + 1)
		}
	}
	if o.Height == 0 {
		o.Height = 104
	}
	o.HideLegend = true
	return t.chart(id, "spark", state, names, []ChartSeries{{Label: o.Title, Color: o.LineColor, Values: values}}, nil, o)
}

func (t Theme) chart(id, kind string, state *ChartState, labels []string, series []ChartSeries, data []ChartSlice, o ChartOptions) *ui.Element {
	if state == nil {
		panic("ceraui: chart needs persistent state")
	}
	if o.Height == 0 {
		o.Height = 176
	}
	o.Height = max(96, min(1000, chartFinite(o.Height)))
	if o.EmptyText == "" {
		o.EmptyText = "No data"
	}
	if o.FormatValue == nil {
		o.FormatValue = chartNumber
	}
	if o.CenterLabel == "" {
		o.CenterLabel = "Total"
	}
	if kind == "radial" && chartFinite(o.Max) <= 0 {
		o.Max = 100
	}
	if o.InnerRadius != nil {
		v := min(.88, max(0, chartFinite(*o.InnerRadius)))
		o.InnerRadius = &v
	}
	m := &chartModel{ChartOptions: o, kind: kind, state: state, labels: slices.Clone(labels), pal: t.Palette(), slices: slices.Clone(data)}
	var keys []ChartSlice
	for i := range m.slices {
		d := &m.slices[i]
		if d.Color.A == 0 {
			d.Color = m.pal.Chart[i%6]
		}
		d.Value = max(0, chartFinite(d.Value))
		m.total = min(math.MaxFloat64, m.total+d.Value)
		keys = append(keys, *d)
	}
	if kind == "radial" || m.total > 0 {
		m.count = len(data)
	}
	visible := 0
	for i := range series {
		if !state.Hidden[i] {
			visible++
		}
	}
	if visible == 0 {
		state.Hidden = nil
	}
	for i, s := range series {
		if s.Color.A == 0 {
			s.Color = m.pal.Chart[i%6]
		}
		keys = append(keys, ChartSlice{Label: s.Label, Color: s.Color})
		if state.Hidden[i] {
			continue
		}
		if len(s.Values) > 0 {
			m.count = len(labels)
		}
		// Snapshot before mounting. Missing samples use the reference's zero baseline.
		values := make([]float64, len(labels))
		for j, v := range s.Values[:min(len(labels), len(s.Values))] {
			values[j] = chartFinite(v)
		}
		s.Values = values
		m.series = append(m.series, s)
	}
	if kind == "radar" && m.count < 3 {
		m.count = 0
	}
	if state.Cursor < 0 || state.Cursor > m.count {
		state.Cursor = 0
	}
	plot := ui.Canvas(id+"/plot", o.Title, nil)
	if m.count > 0 {
		plot = ui.Slider(id+"/plot", o.Title, float64(max(1, state.Cursor)), 1, float64(m.count), 1, func(value float64) { state.Cursor = int(value) }).
			WithSurfacePainter(func(*ui.Painter, ui.SurfaceAppearance) bool { return true }, false).FocusRing(false)
	}
	plot.PaintSurface(func(p *ui.Painter, r ui.Rect) {
		if m.count == 0 {
			p.CenteredText(r, o.EmptyText, m.pal.Muted)
			return
		}
		anchor := m.draw(p, r)
		if p.Focused() {
			p.Stroke(r, m.pal.AccentInk, 10, 1.5)
		}
		if state.Cursor > 0 && state.Cursor <= m.count {
			m.tip(t, p, r, anchor)
		}
	}).Height(o.Height).FontSize(11).FontWeight(500).CornerRadius(10)
	if m.count != 0 {
		inspect := func(e ui.PointerEvent, r ui.Rect) {
			if e.Kind == "leave" || e.Kind == "cancel" || !r.Contains(e.X, e.Y) {
				state.Cursor = 0
				return
			}
			state.Cursor = 1 + max(0, min(m.count-1, m.hit(r, e.X, e.Y)))
		}
		title, rows := m.detail(max(0, state.Cursor-1))
		var description strings.Builder
		description.WriteString(title)
		for _, d := range rows {
			fmt.Fprintf(&description, ", %s %s", d.Label, o.FormatValue(d.Value))
		}
		plot.Role("slider").Description(description.String()).OnHover(inspect).OnPointer(inspect).OnBlur(func() { state.Cursor = 0 }).OnKey(func(e ui.KeyEvent) bool {
			switch e.Key {
			case "Right", "Up":
				state.Cursor = min(state.Cursor+1, m.count)
			case "Left", "Down":
				state.Cursor = max(1, state.Cursor-1)
			case "Home":
				state.Cursor = 1
			case "End":
				state.Cursor = m.count
			case "Escape":
				state.Cursor = 0
			default:
				return false
			}
			return true
		})
	}
	if kind == "spark" {
		return ui.Row(id, plot.Grow(1)).Gap(0)
	}
	body := []*ui.Element{ui.Text(id+"/title", o.Title).FontSize(15).FontWeight(600).TextColor(m.pal.Ink).Height(22), ui.Row(id+"/body", plot.Grow(1))}
	bottom := 28.
	if m.count > 0 && !o.HideLegend {
		bottom = 16
		var legend []*ui.Element
		for i, k := range keys {
			keyID := fmt.Sprintf("%s/legend/%d", id, i)
			ink := m.pal.Ink
			if state.Hidden[i] {
				ink = alpha(ink, .56)
				k.Color = alpha(k.Color, .56)
			}
			dot := ui.Canvas(keyID+"/dot", "", func(p *ui.Painter, r ui.Rect) { p.Fill(r, k.Color, 4.5) }).Width(9).Height(9)
			name := ui.Text(keyID+"/name", k.Label).FontSize(12).TextColor(ink)
			item := ui.Row(keyID, dot, name).Gap(6).Height(27).BoxLayout(ui.BoxLayout{AlignItems: ui.BoxCenter, PaddingSet: true, PaddingLeft: 6, PaddingRight: 6})
			if len(series) > 1 {
				item.Role("togglebutton").Label(k.Label).Checked(!state.Hidden[i]).Disabled(!state.Hidden[i] && len(m.series) == 1).OnActivate(func() {
					if state.Hidden == nil {
						state.Hidden = map[int]bool{}
					}
					if state.Hidden[i] {
						delete(state.Hidden, i)
					} else if len(m.series) > 1 {
						state.Hidden[i] = true
					}
				}).WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
					if a.Hovered {
						p.Fill(a.Bounds, color.NRGBA{255, 255, 255, 38}, 14)
					}
					if !a.Checked {
						r := a.Bounds
						p.Line(r.X+20, r.Y+13, r.X+r.W-6, r.Y+13, 1, ink)
					}
					return true
				}, false)
			}
			legend = append(legend, item)
		}
		body = append(body, ui.Row(id+"/legend", legend...).Gap(8).BoxLayout(ui.BoxLayout{Justify: ui.BoxCenter}))
	}
	return t.Surface(id, body...).CornerRadius(24).Gap(12).BoxLayout(ui.BoxLayout{PaddingSet: true, PaddingTop: 19, PaddingLeft: 20, PaddingRight: 20, PaddingBottom: bottom})
}

func (m *chartModel) detail(index int) (string, []ChartSlice) {
	if len(m.slices) > 0 {
		s := m.slices[index]
		name := s.Label
		if m.kind == "radial" {
			name += " / " + m.FormatValue(m.Max)
			s.Label = ""
		} else {
			s.Label = chartNumber(math.Round(s.Value/m.total*1000)/10) + "%"
		}
		return name, []ChartSlice{s}
	}
	rows := make([]ChartSlice, len(m.series))
	for i, s := range m.series {
		rows[i] = ChartSlice{Label: s.Label, Value: s.Values[index], Color: s.Color}
	}
	return m.labels[index], rows
}
func (m *chartModel) tip(t Theme, p *ui.Painter, r ui.Rect, anchor float64) {
	name, rows := m.detail(m.state.Cursor - 1)
	width := 88.
	p.WithFont(12, 600, func(q *ui.Painter) {
		width = max(width, 26+q.TextWidth(name))
		for _, s := range rows {
			width = max(width, 50+q.TextWidth(s.Label)+q.TextWidth(m.FormatValue(s.Value)))
		}
	})
	box := ui.Rect{X: r.X + 5, Y: r.Y + 6, W: min(width, .94*r.W), H: 20 + float64(len(rows)+1)*19}
	if anchor < r.X+r.W/2 {
		box.X = r.X + r.W - box.W - 5
	}
	t.paint(p, box, floating, 15)
	q := p.Clipped(inset(box, 6))
	q.WithFont(12, 600, func(title *ui.Painter) { title.Text(box.X+13, box.Y+24, name, m.pal.Ink) })
	for i, s := range rows {
		y := box.Y + 43 + 19*float64(i)
		q.Fill(ui.Rect{X: box.X + 13, Y: y - 8, W: 9, H: 9}, s.Color, 5)
		q.Text(box.X+28, y, s.Label, m.pal.Ink)
		v := m.FormatValue(s.Value)
		q.WithFont(12, 600, func(text *ui.Painter) { text.Text(box.X+box.W-13-text.TextWidth(v), y, v, m.pal.Ink) })
	}
}

const fullCircle = 2 * math.Pi

func (m *chartModel) hit(r ui.Rect, x, y float64) int {
	dx, dy := x-r.X-r.W/2, y-r.Y-r.H/2
	angle := math.Mod(math.Atan2(dx, -dy)+fullCircle, fullCircle)
	switch m.kind {
	case "spark":
		return int(math.Round((x - r.X - 5) / max(1, r.W-10) * float64(m.count-1)))
	case "radar":
		return int(math.Round(angle/fullCircle*float64(m.count))) % m.count
	case "pie":
		for i, s := range m.slices {
			angle -= fullCircle * (s.Value / m.total)
			if angle < 0 {
				return i
			}
		}
		return m.count - 1
	case "radial":
		outer := max(1, min(r.W, r.H)/2-5)
		return int(math.Floor((outer - math.Hypot(dx, dy)) / (outer * .56) * float64(m.count)))
	default:
		g := m.grid(r)
		return int(math.Round((x - g.first) / g.dx))
	}
}
func (m *chartModel) draw(p *ui.Painter, r ui.Rect) float64 {
	if r.W < 12 || r.H < 12 {
		return r.X
	}
	switch m.kind {
	case "spark":
		return m.spark(p, r)
	case "radar":
		return m.radar(p, r)
	case "radial", "pie":
		m.rings(p, r)
		return r.X + r.W
	default:
		return m.cartesian(p, r)
	}
}

type chartPoint struct{ x, y float64 }

func chartPolar(x, y, a, r float64) chartPoint {
	return chartPoint{x + r*math.Sin(a), y - r*math.Cos(a)}
}
func chartDot(p *ui.Painter, at chartPoint, radius float64, c color.NRGBA) {
	p.Fill(ui.Rect{X: at.x - radius, Y: at.y - radius, W: 2 * radius, H: 2 * radius}, c, radius)
}
func chartDash(p *ui.Painter, x, y, width, height, gap float64, c color.NRGBA) {
	for i := 0.; i < max(width, height); i += 3 + gap {
		if height == 0 {
			p.Line(x+i, y, x+min(width, i+3), y, 1, c)
		} else {
			p.Line(x, y+i, x, y+min(height, i+3), 1, c)
		}
	}
}

// Use a monotone cubic Hermite interpolant. At a local extremum a horizontal
// tangent keeps the curve inside the range of its two neighbouring samples.
func chartPath(p *ui.Painter, points []chartPoint, curve string, ink color.NRGBA, width, baseline, fillOpacity float64) {
	if len(points) < 2 {
		return
	}
	tangent := make([]float64, len(points))
	for i, b := range points {
		switch i {
		case 0:
			tangent[i] = points[1].y - b.y
		case len(points) - 1:
			tangent[i] = b.y - points[i-1].y
		default:
			a, c := b.y-points[i-1].y, points[i+1].y-b.y
			if a*c > 0 {
				tangent[i] = 2 * a * c / (a + c)
			}
		}
	}
	left := points[0].x
	span := points[len(points)-1].x - left
	if span <= 0 {
		return
	}
	sample := func(i int, u float64) float64 {
		a, b := points[i].y, points[i+1].y
		switch curve {
		case "step":
			return a
		case "linear":
			return a + (b-a)*u
		}
		v := 1 - u
		return a + (b-a)*u*u*(3-2*u) + u*v*(v*tangent[i]-u*tangent[i+1])
	}
	if fillOpacity > 0 {
		top, bottom := baseline, baseline
		for _, x := range points {
			top = min(top, x.y)
			bottom = max(bottom, x.y)
		}
		if bottom > top {
			p.ShadeRounded(ui.Rect{X: left, Y: top, W: span, H: bottom - top}, 0, func(u, v, edge float64) color.NRGBA {
				f := u * float64(len(points)-1)
				i := min(len(points)-2, int(f))
				y := sample(i, f-float64(i))
				py := top + v*(bottom-top)
				if py < min(y, baseline) || py > max(y, baseline) {
					return color.NRGBA{}
				}
				return alpha(ink, fillOpacity*(.55-.535*v))
			})
		}
	}
	for i := 1; i < len(points); i++ {
		a, b := points[i-1], points[i]
		if curve == "step" {
			p.Line(a.x, a.y, b.x, a.y, width, ink)
			p.Line(b.x, a.y, b.x, b.y, width, ink)
			continue
		}
		segments := 1
		if curve != "linear" {
			segments = max(1, int(math.Ceil((b.x-a.x)/2)))
		}
		prev := a
		for k := 1; k <= segments; k++ {
			u := float64(k) / float64(segments)
			next := chartPoint{a.x + (b.x-a.x)*u, sample(i-1, u)}
			p.Line(prev.x, prev.y, next.x, next.y, width, ink)
			prev = next
		}
	}
}

func chartCompact(v float64) string {
	for _, k := range []struct {
		factor float64
		unit   string
	}{{1e12, "T"}, {1e9, "B"}, {1e6, "M"}, {1e3, "K"}} {
		if math.Abs(v) >= k.factor {
			return strconv.FormatFloat(v/k.factor, 'g', 3, 64) + k.unit
		}
	}
	return strconv.FormatFloat(v, 'g', 3, 64)
}

type chartGrid struct {
	lo, hi                               int
	step, factor, first, dx, left, right float64
}

func (m *chartModel) grid(r ui.Rect) chartGrid {
	g := chartGrid{factor: 1}
	magnitude := 0.
	for _, s := range m.series {
		for _, v := range s.Values {
			magnitude = max(magnitude, math.Abs(v))
		}
	}
	// Normalize extreme finite inputs before computing the stacked domain.
	if magnitude > 1e100 || magnitude != 0 && magnitude < 1e-100 {
		g.factor = magnitude
	}
	lo, hi := 0., 0.
	for i := range m.count {
		neg, pos := 0., 0.
		for _, s := range m.series {
			v := s.Values[i] / g.factor
			if m.kind == "bar" && m.Stacked {
				if v < 0 {
					neg += v
					v = neg
				} else {
					pos += v
					v = pos
				}
			}
			lo = min(lo, v)
			hi = max(hi, v)
		}
	}
	if hi == lo {
		hi = 1
	}
	rough := (hi - lo) / 4
	unit := math.Pow(10, math.Floor(math.Log10(rough)))
	for _, u := range []float64{1, 1.5, 2, 2.5, 3, 4, 5, 6, 8, 10} {
		g.step = u * unit
		if g.step >= rough {
			break
		}
	}
	g.lo = int(math.Floor(lo / g.step))
	g.hi = int(math.Ceil(hi / g.step))
	digits := 0
	for i := g.lo; i <= g.hi; i++ {
		digits = max(digits, len(chartCompact(float64(i)*g.step*g.factor)))
	}
	g.left = r.X + min(.26*r.W, float64(7*digits+8))
	n := m.count
	pad := min(24., float64(4*utf8.RuneCountInString(m.labels[n-1])+2))
	if m.kind == "bar" {
		pad = 8
		n++
	}
	g.right = max(g.left+1, r.X+r.W-pad)
	g.dx = (g.right - g.left) / float64(max(1, n-1))
	g.first = g.left
	if m.kind == "bar" || m.count == 1 {
		g.first += g.dx / 2
	}
	return g
}
func (m *chartModel) cartesian(p *ui.Painter, r ui.Rect) float64 {
	g := m.grid(r)
	x := func(i int) float64 { return g.first + float64(i)*g.dx }
	y := func(v float64) float64 { return r.Y + 12 + (r.H-39)*(float64(g.hi)-v/g.step)/float64(g.hi-g.lo) }
	label, line := alpha(m.pal.Ink, .86), alpha(m.pal.Ink, .18)
	for i := g.lo; i <= g.hi; i++ {
		v := float64(i) * g.step
		p.Text(r.X, y(v)+4, chartCompact(v*g.factor), label)
		if i == 0 {
			p.Line(g.left, y(v), g.right, y(v), 1, line)
		} else {
			chartDash(p, g.left, y(v), g.right-g.left, 0, 4, line)
		}
	}
	intervals := max(1, min(m.count-1, int((g.right-g.left)/40)))
	for i := 0; i <= intervals; i++ {
		j := int(math.Round(float64(i*(m.count-1)) / float64(intervals)))
		p.CenteredText(ui.Rect{X: x(j) - 25, Y: r.Y + r.H - 15, W: 50, H: 15}, chartShort(m.labels[j], 5), label)
		if m.count == 1 {
			break
		}
	}
	active := m.state.Cursor - 1
	if active >= 0 {
		chartDash(p, x(active), r.Y+8, 0, r.H-34, 3, alpha(m.pal.Ink, .6))
	}
	lower, upper := make([]float64, m.count), make([]float64, m.count)
	for j, s := range m.series {
		points := make([]chartPoint, m.count)
		for i, v := range s.Values {
			v /= g.factor
			if m.kind != "bar" {
				points[i] = chartPoint{x(i), y(v)}
				continue
			}
			base := 0.
			size := min(40, .7*g.dx)
			center := x(i)
			if m.Stacked {
				stack := upper
				if v < 0 {
					stack = lower
				}
				base = stack[i]
				stack[i] += v
			} else {
				size = min(40, .7*g.dx/float64(len(m.series)))
				center += size * (float64(j) - float64(len(m.series)-1)*.5)
			}
			if v == 0 {
				continue
			}
			box := ui.Rect{X: center - .45*size, Y: min(y(base), y(base+v)), W: .9 * size, H: math.Abs(y(base) - y(base+v))}
			rad := min(.4*size, 6)
			if m.Stacked {
				rad = min(rad, 2)
			}
			c := s.Color
			if active >= 0 && active != i {
				c = alpha(c, .48)
			}
			p.ShadeRounded(box, rad, func(u, v, d float64) color.NRGBA { return alpha(c, 1-.44*v) })
			p.Stroke(box, c, rad, .8)
		}
		if m.kind == "bar" {
			continue
		}
		fill := 0.
		if m.kind == "area" {
			fill = 1
		}
		chartPath(p, points, m.Curve, s.Color, 2.7, y(0), fill)
		for i, point := range points {
			if i != active && m.count > 1 && (m.kind != "line" || g.dx < 24) {
				continue
			}
			radius := 3.2
			if i == active {
				radius = 5
			}
			chartDot(p, point, radius+.75, m.pal.Page)
			chartDot(p, point, radius-.75, s.Color)
		}
	}
	return x(active)
}

func (m *chartModel) radar(p *ui.Painter, r ui.Rect) float64 {
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	radius := max(1, min(r.W/2-43, r.H/2-22))
	limit := chartFinite(m.Max)
	if limit <= 0 {
		for _, s := range m.series {
			for _, v := range s.Values {
				limit = max(limit, v)
			}
		}
		if limit <= 0 {
			limit = 1
		}
	}
	point := func(i int, size float64) chartPoint {
		return chartPolar(cx, cy, float64(i)*fullCircle/float64(m.count), size)
	}
	active := m.state.Cursor - 1
	for i, label := range m.labels {
		dir := point(i, radius)
		grid := alpha(m.pal.Ink, .18)
		for ring := 1; ring <= 4; ring++ {
			d := radius * float64(ring) / 4
			a, b := point(i, d), point(i+1, d)
			p.Line(a.x, a.y, b.x, b.y, 1, grid)
		}
		if i == active {
			grid = alpha(m.pal.Ink, .6)
		}
		p.Line(cx, cy, dir.x, dir.y, 1, grid)
		at := point(i, radius+12)
		name := chartShort(label, 5)
		w := p.TextWidth(name)
		if dir.x < cx-2 {
			at.x -= w
		} else if dir.x < cx+2 {
			at.x -= w / 2
		}
		p.Text(at.x, at.y+4, name, alpha(m.pal.Ink, .86))
	}
	for _, s := range m.series {
		vertices := make([]chartPoint, m.count)
		for i, v := range s.Values {
			vertices[i] = point(i, radius*max(0, min(1, v/limit)))
		}
		// Each angular sector contains one polygon edge. A cross product
		// tests coverage without a separate rasterized bitmap per series.
		p.ShadeRounded(ui.Rect{X: cx - radius, Y: cy - radius, W: 2 * radius, H: 2 * radius}, radius, func(u, v, d float64) color.NRGBA {
			dx, dy := (u-.5)*radius*2, (v-.5)*radius*2
			angle := math.Atan2(dx, -dy)
			if angle < 0 {
				angle += fullCircle
			}
			i := min(m.count-1, int(angle*float64(m.count)/fullCircle))
			a, b := vertices[i], vertices[(i+1)%m.count]
			if (b.x-a.x)*(cy+dy-a.y) > (b.y-a.y)*(cx+dx-a.x) {
				return alpha(s.Color, .22)
			}
			return color.NRGBA{}
		})
		for i, a := range vertices {
			b := vertices[(i+1)%m.count]
			p.Line(a.x, a.y, b.x, b.y, 2, s.Color)
		}
		for i, a := range vertices {
			d := 3.
			if i == active {
				d = 5
			}
			chartDot(p, a, d+.6, m.pal.Page)
			chartDot(p, a, d-.6, s.Color)
		}
	}
	return point(active, radius).x
}

func (m *chartModel) rings(p *ui.Painter, r ui.Rect) {
	radial := m.kind == "radial"
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	outer := min(r.W, r.H)/2 - 5
	inner := .68
	if m.InnerRadius != nil {
		inner = *m.InnerRadius
	}
	if radial {
		inner = .44
	}
	band := outer * (1 - inner)
	if radial {
		band /= float64(m.count)
	}
	stops := make([]float64, m.count+1)
	for i, s := range m.slices {
		if radial {
			stops[i+1] = .75 * fullCircle * min(1, s.Value/m.Max)
		} else {
			stops[i+1] = stops[i] + fullCircle*(s.Value/m.total)
		}
	}
	active := m.state.Cursor - 1
	aa := p.Scale()
	p.ShadeRounded(ui.Rect{X: cx - outer - 1, Y: cy - outer - 1, W: 2*outer + 2, H: 2*outer + 2}, 0, func(u, v, d float64) color.NRGBA {
		x, y := (u-.5)*(outer+1)*2, (v-.5)*(outer+1)*2
		dist := math.Hypot(x, y)
		a := math.Atan2(x, -y)
		if a < 0 {
			a += fullCircle
		}
		i := 0
		coverage := 0.
		rim := outer
		if radial {
			i = int(math.Floor((outer - dist) / band))
			if i < 0 || i >= m.count {
				return color.NRGBA{}
			}
			mid := outer - band*(float64(i)+.5)
			half := (band - min(4., band*.25)) / 2
			rim = mid + half
			start := -.375 * fullCircle
			if a > math.Pi {
				a -= fullCircle
			}
			capDist := func(span float64) float64 {
				if a >= start && a <= start+span {
					return math.Abs(dist - mid)
				}
				first := chartPolar(0, 0, start, mid)
				last := chartPolar(0, 0, start+span, mid)
				return min(math.Hypot(x-first.x, y-first.y), math.Hypot(x-last.x, y-last.y))
			}
			if stops[i+1] > 0 {
				coverage = min(1, .5+(half-capDist(stops[i+1]))*aa)
			}
			if coverage <= 0 {
				return alpha(m.pal.Ink, .12*min(1, .5+(half-capDist(.75*fullCircle))*aa))
			}
		} else {
			if dist < inner*outer-1 || dist > outer+1 {
				return color.NRGBA{}
			}
			i, _ = slices.BinarySearch(stops[1:], a)
			if i == m.count {
				i--
			}
			sweep := stops[i+1] - stops[i]
			if sweep <= 0 {
				return color.NRGBA{}
			}
			edge := outer - dist
			if inner > 0 {
				edge = min(edge, dist-inner*outer)
			}
			if sweep < fullCircle {
				pad := min(.08*sweep, 1.6/(outer-band/2))
				edge = min(edge, dist*(min(a-stops[i], stops[i+1]-a)-pad))
			}
			coverage = min(1, .5+edge*aa)
		}
		if active >= 0 && i != active {
			coverage *= .5
		}
		c := mix(m.slices[i].Color, m.pal.Page, .7*max(0, min(1, .5+(.6-math.Abs(dist-(rim-.8)))*aa)))
		return alpha(c, coverage*(1-.44*v))
	})
	if inner < .42 || outer < 10 {
		return
	}
	value, label := m.total, m.CenterLabel
	if radial || active >= 0 {
		s := m.slices[max(0, active)]
		value, label = s.Value, s.Label
	}
	text := m.FormatValue(value)
	size := min(25, max(6., outer*inner*1.85/max(1, .62*float64(utf8.RuneCountInString(text)))))
	p.WithFont(size, 700, func(q *ui.Painter) {
		q.CenteredText(ui.Rect{X: cx - inner*outer, Y: cy - size*.78, W: inner * outer * 2, H: size * 1.14}, text, m.pal.Ink)
	})
	p.CenteredText(ui.Rect{X: cx - inner*outer, Y: cy + 9, W: inner * outer * 2, H: 15}, chartShort(label, 10), alpha(m.pal.Ink, .86))
}

func sparkPoints(r ui.Rect, values []float64) []chartPoint {
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, v := range values {
		lo = min(lo, chartFinite(v))
		hi = max(hi, chartFinite(v))
	}
	scale := 1.
	if math.IsInf(hi-lo, 0) {
		scale = .5
	}
	pts := make([]chartPoint, len(values))
	for i, v := range values {
		x, y := r.X+r.W*.5, r.Y+r.H*.5
		if hi != lo {
			y = r.Y + (hi*scale-chartFinite(v)*scale)/(hi*scale-lo*scale)*r.H
		}
		if len(values) > 1 && r.W >= 130 {
			x = r.X + r.W*float64(i)/float64(len(values)-1)
		}
		pts[i] = chartPoint{x, y}
	}
	return pts
}
func (m *chartModel) spark(p *ui.Painter, r ui.Rect) float64 {
	for _, f := range []float64{.18, .50, .82} {
		chartDash(p, r.X, r.Y+f*r.H, r.W, 0, 5, alpha(m.pal.Ink, .18))
	}
	s := m.series[0]
	points := sparkPoints(ui.Rect{X: r.X + 5, Y: r.Y + 9, W: r.W - 10, H: r.H - 26}, s.Values)
	chartPath(p, points, m.Curve, s.Color, 2, r.Y+r.H, .62)
	i := m.state.Cursor - 1
	if i < 0 {
		i = len(points) - 1
	} else {
		chartDash(p, points[i].x, r.Y, 0, r.H, 3, alpha(s.Color, .45))
	}
	chartDot(p, points[i], 5, alpha(s.Color, .22))
	chartDot(p, points[i], 3, s.Color)
	return points[i].x
}

type MetricOptions struct {
	Change    *float64
	Data      []float64
	LineColor color.NRGBA
}

func (t Theme) MetricCard(id, title, value string, o MetricOptions) *ui.Element {
	pal := t.Palette()
	line := o.LineColor
	if line.A == 0 {
		line = pal.Chart[0]
	}
	values := slices.Clone(o.Data)
	change := ""
	if o.Change != nil && chartFinite(*o.Change) == *o.Change {
		if *o.Change > 0 {
			change = "↗ "
		} else if *o.Change < 0 {
			change = "↘ "
		}
		change += chartNumber(math.Abs(*o.Change)) + "%"
	}
	height := 44.
	if change != "" {
		height += 27
	}
	body := ui.Canvas(id+"/metric", value, func(p *ui.Painter, r ui.Rect) {
		size := max(24, min(36, r.W*.11))
		trend := 0.
		if len(values) > 1 {
			trend = min(170, r.W*.42)
			h := trend * 48 / 118
			pts := sparkPoints(ui.Rect{X: r.X + r.W - trend + 3, Y: r.Y + (r.H-h)/2 + h/8, W: trend - 7, H: h * 2 / 3}, values)
			chartPath(p, pts, "", line, 2.7, r.Y+(r.H+h)/2, 1)
			chartDot(p, pts[len(pts)-1], 4, pal.Page)
			chartDot(p, pts[len(pts)-1], 3, line)
		}
		p.WithFont(size, 600, func(q *ui.Painter) {
			available := max(1, r.W-trend-4)
			if w := q.TextWidth(value); w > available {
				size = max(6, size*available/w)
			}
		})
		p.WithFont(size, 600, func(q *ui.Painter) {
			q.Clipped(ui.Rect{X: r.X, Y: r.Y, W: r.W - trend, H: r.H}).Text(r.X, r.Y+size, value, pal.Ink)
		})
		if change != "" {
			p.WithFont(12, 600, func(q *ui.Painter) {
				b := ui.Rect{X: r.X, Y: r.Y + 1.18*size + 6, W: q.TextWidth(change) + 18, H: 23}
				t.paint(q, b, tinyInset, -1)
				q.CenteredText(b, change, pal.Positive)
			})
		}
	}).Height(height).Description(change)
	return t.Surface(id, ui.Text(id+"/title", title).Height(22).FontSize(15).FontWeight(600).TextColor(pal.Ink), ui.Row(id+"/body", body.Grow(1))).CornerRadius(24).Gap(7).BoxLayout(ui.BoxLayout{PaddingSet: true, PaddingLeft: 20, PaddingRight: 20, PaddingTop: 19, PaddingBottom: 16})
}
