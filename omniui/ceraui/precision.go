package ceraui

import (
	"fmt"
	"image/color"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/icon/lucide"
)

// ScaleState belongs to a Dial or LevelSlider. Keep it between mounts so a
// captured drag can be cancelled even after a view rebuild.
type ScaleState struct {
	Value              float64
	startY, startIndex float64
	fine, dragging     bool
}

type ScaleOptions struct {
	Min, Max, Step float64 // Defaults to 0..100, step 1.
	Size           float64 // Dial diameter, default 180.
	Unit           string  // Defaults to "%". Use HideUnit to remove.
	HideUnit       bool
	Locale         string
	OnChange       func(float64)
}

type precisionScale struct {
	ScaleOptions
	state *ScaleState
	last  float64
}

func newPrecisionScale(state *ScaleState, o ScaleOptions) precisionScale {
	if state == nil {
		panic("ceraui: missing scale state")
	}
	if o.Min == 0 && o.Max == 0 {
		o.Max = 100
	}
	o.Min = chartFinite(o.Min)
	o.Max = max(o.Min, chartFinite(o.Max))
	if o.Step <= 0 || chartFinite(o.Step) == 0 {
		o.Step = 1
	}
	if o.Unit == "" {
		o.Unit = "%"
	}
	if o.HideUnit {
		o.Unit = ""
	}
	if chartFinite(o.Size) <= 0 {
		o.Size = 180
	}
	n := min(1<<53-1, (o.Max-o.Min)/o.Step)
	last := math.Floor(n + max(n, 1)*9e-16)
	if math.IsInf(o.Step*last, 0) || math.IsInf(o.Min+o.Step*last, 0) {
		last = 0
	}
	q := precisionScale{ScaleOptions: o, state: state, last: last}
	state.Value = q.at(q.index())
	return q
}
func (q precisionScale) index() float64 {
	return max(0, min(q.last, math.Round((chartFinite(q.state.Value)-q.Min)/q.Step)))
}
func (q precisionScale) at(i float64) float64 {
	v := q.Min + q.Step*max(0, min(q.last, math.Round(i)))
	// Limit formatting noise without discarding the precision of small steps.
	clean, err := strconv.ParseFloat(strconv.FormatFloat(v, 'g', 15, 64), 64)
	if err == nil && math.Abs(clean-v) < q.Step*1e-8 {
		return clean
	}
	return v
}
func (q precisionScale) choose(i float64) {
	v := q.at(i)
	if v != q.state.Value {
		q.state.Value = v
		if q.OnChange != nil {
			q.OnChange(v)
		}
	}
}
func (q precisionScale) slider(id, label string) *ui.Element {
	return ui.Slider(id, label, q.state.Value, q.Min, q.at(q.last), q.Step, func(v float64) { q.choose((v - q.Min) / q.Step) }).
		Description(chartNumber(q.state.Value)+q.Unit).
		WithSurfacePainter(func(*ui.Painter, ui.SurfaceAppearance) bool { return true }, false).
		OnKey(func(ev ui.KeyEvent) bool {
			switch ev.Key {
			case "PageUp":
				q.choose(q.index() + max(1, math.Round(q.last*.1)))
			case "PageDown":
				q.choose(q.index() - max(1, math.Round(q.last*.1)))
			default:
				return false
			}
			return true
		})
}
func precisionName(locale, en, zh string) string {
	if strings.HasPrefix(strings.ToLower(locale), "zh") {
		return zh
	}
	return en
}

// Dial uses angular positioning around its rim; dragging the centre upward
// increases the value relative to the original press.
func (t Theme) Dial(id, label string, state *ScaleState, o ScaleOptions) *ui.Element {
	q := newPrecisionScale(state, o)
	if label == "" {
		label = precisionName(o.Locale, "Volume", "音量")
	}
	pal := t.Palette()
	grip := func(e ui.PointerEvent, r ui.Rect) {
		x, y := e.X-r.X-r.W/2, e.Y-r.Y-r.H/2
		size := min(r.W, r.H)
		d := math.Hypot(x, y)
		switch e.Kind {
		case "cancel":
			if state.dragging {
				q.choose(state.startIndex)
			}
			state.dragging = false
			return
		case "up":
			state.dragging = false
			return
		case "down":
			state.startY, state.startIndex = e.Y, q.index()
			state.fine, state.dragging = d < .26*size, true
		case "move":
		default:
			return
		}
		if !state.dragging || size <= 0 {
			return
		}
		if state.fine {
			q.choose(state.startIndex + (state.startY-e.Y)*q.last/size)
			return
		}
		if d < .14*size {
			return
		}
		degrees := math.Atan2(x, -y) * 180 / math.Pi
		if e.Kind == "move" && math.Abs(degrees) > 135 {
			if q.index() < q.last/2 {
				q.choose(0)
			} else {
				q.choose(q.last)
			}
			return
		}
		q.choose((degrees + 135) * q.last / 270)
	}
	return q.slider(id, label).Width(q.Size).Height(q.Size).CornerRadius(min(q.Size/2, 128)).FocusRing(false).
		OnPointer(grip).PaintSurface(func(p *ui.Painter, r ui.Rect) {
		cx, cy, size := r.X+r.W/2, r.Y+r.H/2, min(r.W, r.H)
		if size <= 1 {
			return
		}
		square := func(w float64) ui.Rect { return ui.Rect{X: cx - w/2, Y: cy - w/2, W: w, H: w} }
		scale := size / 200
		fraction := q.index() / max(1, q.last)
		if p.Focused() {
			p.Stroke(square(size), pal.AccentInk, size/2, 1.5)
		}
		for i := 0; i <= 60; i++ {
			a := (4.5*float64(i) - 135) * math.Pi / 180
			tone := mix(pal.Page, pal.Muted, .44)
			if fraction > 0 && float64(i) <= 60*fraction {
				tone = pal.Accent
			}
			outer, inner, width := 95., 89., 1.6
			if i%5 == 0 {
				outer, inner, width = 97, 86, 2.2
			}
			start, end := chartPolar(cx, cy, a, outer*scale), chartPolar(cx, cy, a, inner*scale)
			p.Line(start.x, start.y, end.x, end.y, width*scale, tone)
		}
		t.paint(p, square(size*.75), socket, -1)
		face := size * .66
		if state.dragging && !p.Theme().ReduceMotion {
			face *= .985
		}
		box := square(face)
		t.paint(p, box, keycap, -1)
		shine := .46
		if t.Dark {
			shine = .07
		}
		p.ShadeRounded(box, face/2, func(u, v, d float64) color.NRGBA {
			return alpha(rgb(0xffffff), shine*max(0, 1-math.Hypot((u-.24)/.77, (v-.1)/.65)))
		})
		a := (fraction*270 - 135) * math.Pi / 180
		start, end := chartPolar(cx, cy, a, face*.33), chartPolar(cx, cy, a, face*.445)
		p.Line(start.x, start.y+1, end.x, end.y+1, face*.03, pal.Light)
		p.Line(start.x, start.y, end.x, end.y, face*.03, pal.Accent)
		number := chartNumber(state.Value)
		sizeText := min(72, max(6, size*min(.19, .88/(float64(len(number))+.6*float64(utf8.RuneCountInString(q.Unit))))))
		p.WithFont(sizeText, 500, func(digits *ui.Painter) {
			digits.WithFont(max(6, sizeText/2), 500, func(units *ui.Painter) {
				w := digits.TextWidth(number)
				x, y := cx-(w+units.TextWidth(q.Unit)+sizeText*.1)/2, cy+sizeText*.35
				digits.Text(x, y, number, pal.Ink)
				units.Text(x+w+.1*sizeText, y, q.Unit, pal.Muted)
			})
		})
		p.WithFont(min(72, max(11, .07*size)), 500, func(q *ui.Painter) {
			q.CenteredText(ui.Rect{X: cx - .29*size, Y: cy + .41*size, W: .58 * size, H: .09 * size}, label, pal.Muted)
		})
	})
}

func (t Theme) instrumentKey(id, label, icon string, size float64, click func()) *ui.Element {
	return t.IconButton(id, label, lucide.Must(icon), click).Width(size).Height(size).CornerRadius(size / 2)
}
func (t Theme) LevelSlider(id, label string, state *ScaleState, o ScaleOptions) *ui.Element {
	q := newPrecisionScale(state, o)
	if label == "" {
		label = precisionName(o.Locale, "Level", "强度")
	}
	pal := t.Palette()
	caption := ui.Row(id+"/caption",
		ui.Label(id+"/label", label).Grow(1).TextColor(pal.Muted),
		ui.Text(id+"/value", chartNumber(state.Value)+q.Unit).FontWeight(600).FontSize(17).TextColor(pal.Ink),
	).BoxLayout(ui.BoxLayout{AlignItems: ui.BoxCenter, PaddingSet: true, PaddingLeft: 4, PaddingRight: 4})
	minus := t.instrumentKey(id+"/decrease", precisionName(o.Locale, "Decrease ", "减小")+label, "minus", 36, func() { q.choose(q.index() - 1) }).Disabled(q.index() == 0)
	plus := t.instrumentKey(id+"/increase", precisionName(o.Locale, "Increase ", "增大")+label, "plus", 36, func() { q.choose(q.index() + 1) }).Disabled(q.index() == q.last)
	scale := q.slider(id+"/scale", label).Grow(1).Height(44).Cursor("resize-ew").FocusRing(false).
		OnPointer(func(ev ui.PointerEvent, r ui.Rect) {
			switch ev.Kind {
			case "cancel":
				if state.dragging {
					q.choose(state.startIndex)
				}
				state.dragging = false
			case "up":
				state.dragging = false
			case "down":
				state.startIndex = q.index()
				state.dragging = true
				fallthrough
			case "move":
				if state.dragging {
					q.choose((ev.X - r.X - 2) / max(1, r.W-4) * q.last)
				}
			}
		}).PaintSurface(func(p *ui.Painter, r ui.Rect) {
		t.paint(p, r, socket, -1)
		if p.Focused() {
			p.Stroke(r, pal.AccentInk, r.H/2, 1.5)
		}
		on := int(math.Round(41 * q.index() / max(1, q.last)))
		w := min(2, max(0, r.W-24)*.013)
		for i := range 41 {
			h := 12.
			if i%5 == 0 {
				h = 20
			}
			bar := ui.Rect{X: r.X + 12 + (r.W-24-w)*float64(i)/40, Y: r.Y + (r.H-h)/2, W: w, H: h}
			col := alpha(pal.Muted, .43)
			if i < on {
				col = pal.Accent
				glow := bar
				glow.Y++
				p.Fill(glow, pal.Light, 1)
			}
			p.Fill(bar, col, 1)
		}
	})
	return ui.Column(id, caption, ui.Row(id+"/body", minus, scale, plus).BoxLayout(ui.BoxLayout{AlignItems: ui.BoxCenter}).Gap(11)).Gap(14).Width(318)
}

type timeSegment struct {
	draft   string
	editing bool
	last    int
}

func (t Theme) timePart(id, label, locale string, part *timeSegment, value, maximum int, size float64, locked bool, set func(int)) *ui.Element {
	pal := t.Palette()
	if part.last != value || locked {
		part.editing = false
		part.last = value
	}
	commit := func(v int) {
		part.last = v
		if v != value {
			set(v)
		}
	}
	selectValue := func(v int) { part.editing = false; commit((v + maximum + 1) % (maximum + 1)) }
	typeDigits := func(text string) {
		candidate := text
		if part.editing {
			candidate = part.draft + text
		}
		if len(candidate) > 2 || strings.Trim(candidate, "0123456789") != "" {
			return
		}
		if n, err := strconv.Atoi(candidate); err == nil && n <= maximum {
			part.editing = true
			part.draft = candidate
			commit(n)
		}
	}
	nudge := func(button, key, verb string, n int) *ui.Element {
		if locked {
			return ui.Column(id + button).Height(28)
		}
		return t.IconButton(id+button, verb+label, lucide.Must(key), func() { selectValue(value + n) }, ButtonOptions{Variant: Ghost}).
			Height(28).Width(size * 2.2).TextColor(pal.Muted)
	}
	digits := ui.Canvas(id, label, func(p *ui.Painter, r ui.Rect) {
		text := fmt.Sprintf("%02d", value)
		if part.editing && p.Focused() {
			text = part.draft
		}
		p.CenteredText(r, text, pal.Ink)
	}).Height(1.88*size).FontSize(size).FontWeight(400).CornerRadius(16).SpinValue(value, 0, maximum).
		OnTextInput(typeDigits).OnPaste(func(text string) { part.editing = false; typeDigits(text) }).
		OnBlur(func() { part.editing = false }).
		OnKey(func(ev ui.KeyEvent) bool {
			switch ev.Key {
			case "Up":
				selectValue(value + 1)
			case "Down":
				selectValue(value - 1)
			case "Home":
				selectValue(0)
			case "End":
				selectValue(maximum)
			case "Enter", "Escape":
				part.editing = false
			case "Backspace", "Delete":
				if part.editing && len(part.draft) > 0 && ev.Key == "Backspace" {
					part.draft = part.draft[:len(part.draft)-1]
					if n, err := strconv.Atoi(part.draft); err == nil {
						commit(n)
					}
				} else {
					part.draft = ""
				}
				part.editing = true
			default:
				return false
			}
			return true
		})
	t.skin(digits, socket, 16)
	return ui.Column(id+"/field",
		nudge("/up", "chevron-up", precisionName(locale, "Increase ", "增加"), 1),
		digits, nudge("/down", "chevron-down", precisionName(locale, "Decrease ", "减少"), -1),
	).Gap(6).Width(size * 2.2).Disabled(locked)
}
func (t Theme) timeColon(id string, size float64) *ui.Element {
	return ui.Canvas(id, "", func(p *ui.Painter, r ui.Rect) {
		r.Y -= .06 * size
		p.CenteredText(r, ":", t.Palette().Accent)
	}).FontSize(size).Width(.29 * size).Height(1.2 * size)
}

type TimePickerState struct {
	Value  string // 24-hour HH:mm, empty defaults to noon
	Locale string
	parts  [2]timeSegment
}

func (t Theme) TimePicker(id, label string, state *TimePickerState, onChange func(string)) *ui.Element {
	if state == nil {
		panic("ceraui: missing time picker state")
	}
	if state.Value == "" {
		state.Value = "12:00"
	}
	if label == "" {
		label = precisionName(state.Locale, "Time", "时间")
	}
	at, err := time.Parse("15:04", state.Value)
	if err != nil || len(state.Value) != 5 {
		state.Value = "00:00"
		at = time.Time{}
	}
	set := func(h, m int) {
		state.Value = fmt.Sprintf("%02d:%02d", h, m)
		if onChange != nil {
			onChange(state.Value)
		}
	}
	return ui.Row(id,
		t.timePart(id+"/hour", precisionName(state.Locale, "Hours", "小时"), state.Locale, &state.parts[0], at.Hour(), 23, 36, false, func(n int) { set(n, at.Minute()) }),
		t.timeColon(id+"/colon", 36),
		t.timePart(id+"/minute", precisionName(state.Locale, "Minutes", "分钟"), state.Locale, &state.parts[1], at.Minute(), 59, 36, false, func(n int) { set(at.Hour(), n) }),
	).Role("group").Label(label).BoxLayout(ui.BoxLayout{AlignItems: ui.BoxCenter}).Gap(10).Width(189)
}

type CountdownState struct {
	Seconds                  int // Initial duration, 0..359999 (99:59:59).
	Locale                   string
	OnDurationChange         func(int)
	OnComplete               func()
	parts                    [3]timeSegment
	initial, remaining, last time.Duration
	running                  bool
}

func (c *CountdownState) Running() bool            { return c.running }
func (c *CountdownState) Remaining() time.Duration { return c.remaining }
func (c *CountdownState) Reset() {
	c.Seconds = max(0, min(359999, c.Seconds))
	c.initial = time.Duration(c.Seconds) * time.Second
	c.running = false
	c.remaining = c.initial
}
func (c *CountdownState) advance(now time.Duration, active, reduced bool) {
	elapsed := max(0, now-c.last)
	c.last = now
	if !active {
		c.running = false
		return
	}
	if !c.running {
		return
	}
	c.remaining = max(0, c.remaining-elapsed)
	if c.remaining == 0 {
		c.running = false
		if c.OnComplete != nil {
			c.OnComplete()
		}
	}
}

// Countdown requests a wakeup on the next whole second, independently of
// visual animation. The surface clock is the only time source.
func (t Theme) Countdown(id, label string, c *CountdownState) *ui.Element {
	if c == nil {
		panic("ceraui: missing countdown state")
	}
	if c.Seconds < 0 || c.Seconds > 359999 || time.Duration(c.Seconds)*time.Second != c.initial {
		c.Reset()
	}
	if label == "" {
		label = precisionName(c.Locale, "Countdown", "倒计时")
	}
	seconds := int((c.remaining + time.Second - 1) / time.Second)
	names := []string{precisionName(c.Locale, "Hours", "小时"), precisionName(c.Locale, "Minutes", "分钟"), precisionName(c.Locale, "Seconds", "秒")}
	var display []*ui.Element
	for i, unit := range []int{3600, 60, 1} {
		field := id + []string{"/hour", "/minute", "/second"}[i]
		if i > 0 {
			display = append(display, t.timeColon(field+"/colon", 27))
		}
		value, limit := seconds/unit, 99
		if i != 0 {
			value %= 60
			limit = 59
		}
		display = append(display, t.timePart(field, names[i], c.Locale, &c.parts[i], value, limit, 27, c.running, func(next int) {
			c.Seconds = seconds + unit*(next-value)
			c.Reset()
			if c.OnDurationChange != nil {
				c.OnDurationChange(c.Seconds)
			}
		}))
	}
	name := precisionName(c.Locale, "Start", "开始")
	icon := "play"
	if c.running {
		name = precisionName(c.Locale, "Pause", "暂停")
		icon = "pause"
	} else if c.remaining > 0 && c.remaining != c.initial {
		name = precisionName(c.Locale, "Resume", "继续")
	}
	center := ui.BoxLayout{AlignItems: ui.BoxCenter, Justify: ui.BoxCenter}
	reset := t.instrumentKey(id+"/reset", precisionName(c.Locale, "Reset", "复位"), "rotate-ccw", 42, c.Reset).Disabled(!c.running && c.remaining == c.initial)
	play := t.instrumentKey(id+"/play", name, icon, 42, func() {
		if c.remaining <= 0 {
			c.remaining = c.initial
		}
		c.running = !c.running
	}).Disabled(c.initial <= 0)
	bar := t.Progress(id+"/track", label, float64(c.remaining), float64(c.initial)).Height(7).Width(0)
	return ui.Column(id,
		ui.Row(id+"/readout", display...).Gap(6.9).BoxLayout(center),
		ui.Column(id+"/progress", bar).BoxLayout(ui.BoxLayout{PaddingSet: true, PaddingTop: 12, PaddingBottom: 19}),
		ui.Row(id+"/actions", reset, play).Gap(20).BoxLayout(center),
	).Width(246).Gap(0).Role("group").Label(label).ObserveFrame(c.advance).WakeAfter(func(time.Duration) time.Duration {
		// If the clock passed a boundary after View was built, show the new
		// digits immediately, including the final zero, before going idle.
		if seconds != int((c.remaining+time.Second-1)/time.Second) {
			return time.Millisecond
		}
		if !c.running {
			return 0
		}
		return (c.remaining-1)%time.Second + 1
	})
}
