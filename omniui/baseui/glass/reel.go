package glass

import (
	"fmt"
	"math"
	"strconv"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/internal/optics"
)

type ReelMode uint8

const (
	DateOnly ReelMode = iota
	TimeOnly
	DateAndTime
)

type DateReelOptions struct {
	Mode             ReelMode
	MinYear, MaxYear int // Inclusive. Zero defaults to 1 and 9999 respectively.
	OnChange         func(time.Time)
}

// DateReelState keeps each drum's position across remounts. The date uses
// Value's location and preserves seconds and nanoseconds while editing.
type DateReelState struct {
	Value time.Time
	drums [5]drum
}
type drum struct {
	offset                      spring
	dragging                    bool
	down, last, velocity, wheel float64
	stamp, typedAt              time.Duration
	digits                      string
}

const rowHeight = 32.

var segments = [5]string{"year", "month", "day", "hour", "minute"}

func fields(v time.Time) [5]int {
	return [5]int{v.Year(), int(v.Month()), v.Day(), v.Hour(), v.Minute()}
}

func days(y, m int) int { return time.Date(y, time.Month(m)+1, 0, 0, 0, 0, 0, time.UTC).Day() }

func (s *DateReelState) change(i, n int, o DateReelOptions) {
	old := s.Value
	values := fields(old)
	values[i] = n
	values[2] = min(values[2], days(values[0], values[1]))
	v := time.Date(values[0], time.Month(values[1]), values[2], values[3], values[4], old.Second(), old.Nanosecond(), old.Location())
	if !v.Equal(old) {
		s.Value = v
		if o.OnChange != nil {
			o.OnChange(v)
		}
	}
}

// DateReel provides numeric date/time segments. Drag or flick vertically,
// scroll, type digits, or use arrows and Home/End. A drag only commits on up.
func DateReel(id, label string, s *DateReelState, o DateReelOptions) *ui.Element {
	if s == nil {
		panic("glass: nil date reel state")
	}
	if o.MinYear == 0 {
		o.MinYear = 1
	}
	if o.MaxYear == 0 {
		o.MaxYear = 9999
	}
	if o.MinYear < 1 || o.MaxYear > 9999 || o.MinYear > s.Value.Year() || o.MaxYear < s.Value.Year() || o.Mode > DateAndTime {
		panic("glass: invalid date reel range or mode")
	}
	start, end := 0, 5
	if o.Mode == DateOnly {
		end = 3
	}
	if o.Mode == TimeOnly {
		start = 3
	}
	var wheels []*ui.Element
	for i := start; i < end; i++ {
		d := &s.drums[i]
		name := segments[i]
		lo := [5]int{o.MinYear, 1, 1, 0, 0}[i]
		hi := func() int { return [5]int{o.MaxYear, 12, days(s.Value.Year(), int(s.Value.Month())), 23, 59}[i] }
		value := func() int { return fields(s.Value)[i] }
		clamp := func(n int) int { return min(hi(), max(lo, n)) }
		set := func(n int) {
			n = clamp(n)
			prev := value()
			s.change(i, n, o)
			d.offset.set(max(-4, min(4, d.offset.value+float64(prev-value()))))
			d.offset.aim(0)
		}
		cell := ui.Canvas(id+"/"+name, label+" "+name, nil).SpinValue(value(), lo, hi()).Height(152).Grow(1).FontSize(16).FontWeight(500)
		if i == 0 {
			cell.Grow(1.45)
		}
		cell.WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
			r := a.Bounds
			center := r.Y + r.H/2
			if a.Focused {
				p.Fill(ui.Rect{X: r.X, Y: center - 18, W: r.W, H: 36}, tint(p.Theme().Accent, 40), 12)
			}
			offset := d.offset.sample(p)
			if d.dragging {
				offset = d.offset.value
			}
			current := value()
			base := int(math.Round(offset))
			for j := base - 2; j <= base+2; j++ {
				n := current + j
				if n < lo || n > hi() {
					continue
				}
				dist := float64(j) - offset
				y := center + rowHeight*2.45*math.Sin(dist/2.45)
				alpha := max(.12, 1-math.Abs(dist)*.38)
				if a.Disabled {
					alpha *= .45
				}
				text := fmt.Sprintf("%02d", n)
				if i == 0 {
					text = fmt.Sprintf("%04d", n)
				} else if i == 1 {
					text = time.Month(n).String()[:3]
				}
				p.CenteredText(ui.Rect{X: r.X, Y: y - 14, W: r.W, H: 28}, text, tint(p.Theme().Text, uint8(alpha*255)))
			}
			return true
		}, false)
		cell.OnKey(func(ev ui.KeyEvent) bool {
			if d.dragging {
				if ev.Key == "Escape" {
					d.dragging = false
					d.offset.aim(0)
				}
				return true
			}
			switch ev.Key {
			case "Up":
				set(value() + 1)
			case "Down":
				set(value() - 1)
			case "PageUp":
				set(value() + 5)
			case "PageDown":
				set(value() - 5)
			case "Home":
				set(lo)
			case "End":
				set(hi())
			case "Left", "Right":
				step := 1
				if (ev.Key == "Left") != ev.RTL {
					step = -1
				}
				if next := i + step; next >= start && next < end && ev.RequestFocus != nil {
					ev.RequestFocus(id + "/" + segments[next])
				}
			default:
				return false
			}
			d.digits = ""
			return true
		}).OnTextInput(func(text string) {
			if d.dragging {
				return
			}
			count := 2
			if i == 0 {
				count = 4
			}
			for _, digit := range text {
				if digit < '0' || digit > '9' {
					continue
				}
				if len(d.digits) >= count || d.offset.now-d.typedAt > time.Second {
					d.digits = ""
				}
				d.typedAt = d.offset.now
				d.digits += string(digit)
				if n, err := strconv.Atoi(d.digits); err == nil && n == clamp(n) && (i != 0 || len(d.digits) == count) {
					set(n)
				}
			}
		}).OnBlur(func() { d.digits = ""; d.wheel = 0 })
		cell.OnWheel(func(ev ui.WheelEvent) bool {
			if ev.DeltaY == 0 || d.dragging {
				return false
			}
			if value() == lo && ev.DeltaY < 0 || value() == hi() && ev.DeltaY > 0 {
				d.wheel = 0
				return false
			}
			d.digits = ""
			d.wheel += max(-120, min(120, ev.DeltaY))
			if steps := int(d.wheel / 16); steps != 0 {
				d.wheel -= float64(steps) * 16
				set(value() + steps)
			}
			return true
		}).OnPointer(func(ev ui.PointerEvent, r ui.Rect) {
			switch ev.Kind {
			case "down":
				d.digits = ""
				d.dragging = true
				d.down, d.last, d.velocity, d.stamp = ev.Y, ev.Y, 0, d.offset.now
				d.offset.set(0)
			case "move", "up":
				if !d.dragging {
					return
				}
				dt := d.offset.now - d.stamp
				if dt > 0 && ev.Y != d.last {
					d.velocity = max(-3, min(3, (d.last-ev.Y)/rowHeight*.085/dt.Seconds()))
					d.last, d.stamp = ev.Y, d.offset.now
				}
				raw := (d.down - ev.Y) / rowHeight
				bounded := max(float64(lo-value()), min(float64(hi()-value()), raw))
				d.offset.set(bounded + .42*math.Tanh(raw-bounded))
				if ev.Kind == "up" {
					d.dragging = false
					if math.Abs(raw) < .12 {
						bounded = math.Round((ev.Y - r.Y - r.H/2) / rowHeight)
					} else if d.offset.now-d.stamp < 90*time.Millisecond {
						bounded += d.velocity
					}
					set(value() + int(math.Round(bounded)))
				}
			case "cancel":
				d.dragging = false
				d.offset.aim(0)
			}
		})
		wheels = append(wheels, d.offset.bind(cell))
	}
	return ui.Row(id, wheels...).Role("group").Label(label).Padding(4).Gap(2).PaintSurface(func(p *ui.Painter, r ui.Rect) {
		optics.Lens{Radius: 23, Bend: 13, Tint: tint(p.Theme().Surface, 58), Blur: 3}.Paint(p, r)
		r = ui.Rect{X: r.X + 5, Y: r.Y + r.H/2 - 19, W: r.W - 10, H: 38}
		optics.Lens{Radius: 17, Bend: 7, Elevation: 1.4, Tint: controlTint(p.Theme())}.Paint(p, r)
	})
}
