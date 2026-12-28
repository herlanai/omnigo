package ceraui

import (
	"fmt"
	"image/color"
	"math"
	"strconv"
	"strings"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/icon/lucide"
)

// ColorPickerState preserves achromatic hue and numeric drafts across frames.
// The picker represents opaque sRGB colors. A zero state defaults to #91ABA2.
type ColorPickerState struct {
	Value                  color.NRGBA
	Open                   bool
	hue, saturation, value float64
	synced, original       color.NRGBA
	channels               [4]*ui.TextBuffer
	dragStart              [3]float64
}
type ColorPickerOptions struct {
	Swatches []color.NRGBA
	OnChange func(color.NRGBA)
	// Sample is optional. The application supplies screen color acquisition.
	Sample func() (color.NRGBA, bool)
}

func colorLabel(c color.NRGBA) string { return fmt.Sprintf("#%02X%02X%02X", c.R, c.G, c.B) }
func spectrum(h, s, v float64) color.NRGBA {
	channel := func(offset float64) uint8 {
		k := math.Mod(h*6+offset, 6)
		return uint8(math.Round(255 * v * (1 - s*max(0, min(1, k, 4-k)))))
	}
	return color.NRGBA{R: channel(5), G: channel(3), B: channel(1), A: 255}
}
func (s *ColorPickerState) syncColor(c color.NRGBA) {
	r, g, b := float64(c.R), float64(c.G), float64(c.B)
	high, low := max(r, g, b), min(r, g, b)
	span := high - low
	s.value = high / 255
	if high != 0 {
		s.saturation = span / high
	}
	if span > 0 {
		switch high {
		case r:
			s.hue = (g - b) / span
		case g:
			s.hue = 2 + (b-r)/span
		case b:
			s.hue = 4 + (r-g)/span
		}
		s.hue = math.Mod(6+s.hue, 6) / 6
	}
}
func (s *ColorPickerState) syncFields(except int) {
	c := s.Value
	for i, v := range []string{colorLabel(c), strconv.Itoa(int(c.R)), strconv.Itoa(int(c.G)), strconv.Itoa(int(c.B))} {
		if i == except {
			continue
		}
		if b := s.channels[i]; b == nil || b.String() != v {
			s.channels[i] = ui.NewTextBuffer(v)
		}
	}
	s.synced = c
}
func colorDisc(p *ui.Painter, r ui.Rect, c color.NRGBA, width float64) {
	p.RaisedShadow(r, r.H/2, 3, 1.5, 70)
	p.Fill(r, c, r.H/2)
	p.Stroke(r, rgb(0xffffff), r.H/2, width)
}
func (t Theme) ColorPicker(id, label string, s *ColorPickerState, o ColorPickerOptions) *ui.Element {
	if s.Value == (color.NRGBA{}) {
		s.Value = rgb(0x91aba2)
	}
	s.Value.A = 255
	if s.channels[0] == nil || s.synced != s.Value {
		s.syncColor(s.Value)
		s.syncFields(-1)
		s.original = s.Value
	}
	current := s.Value
	preview := ui.Canvas(id+"/swatch", "", func(p *ui.Painter, r ui.Rect) { colorDisc(p, r, current, 1) }).Width(32).Height(32)
	trigger := ui.Row(id+"/trigger", preview, ui.Label(id+"/value", colorLabel(current)).TextColor(t.Palette().Ink)).Height(46).Gap(9).BoxLayout(fieldBox(7, 16)).Label(label).Description(colorLabel(current)).Role("button").Expanded(s.Open).OnActivate(func() { s.original = s.Value; s.Open = true })
	t.skin(trigger, socket, -1)
	if !s.Open {
		return ui.Column(id, trigger).Width(136).Gap(0)
	}

	apply := func(c color.NRGBA, editing int) {
		c.A = 255
		changed := c != s.Value
		s.Value = c
		s.syncFields(editing)
		if changed && o.OnChange != nil {
			o.OnChange(c)
		}
	}
	pick := func(c color.NRGBA) { s.syncColor(c); apply(c, -1) }
	adjust := func(h, sat, v float64) {
		s.hue = max(0, min(1, h))
		s.saturation = max(0, min(1, sat))
		s.value = max(0, min(1, v))
		apply(spectrum(s.hue, s.saturation, s.value), -1)
	}
	cancel := func() { s.Open = false; pick(s.original) }
	finish := func() { s.Open = false; s.syncFields(-1) }
	drag := func(isHue bool) func(ui.PointerEvent, ui.Rect) {
		return func(e ui.PointerEvent, r ui.Rect) {
			switch e.Kind {
			case "cancel":
				adjust(s.dragStart[0], s.dragStart[1], s.dragStart[2])
				return
			case "down":
				s.dragStart = [3]float64{s.hue, s.saturation, s.value}
			case "move", "up":
			default:
				return
			}
			if isHue {
				adjust((e.X-r.X-11)/max(1, r.W-22), s.saturation, s.value)
			} else {
				adjust(s.hue, (e.X-r.X)/max(1, r.W), 1-(e.Y-r.Y)/max(1, r.H))
			}
		}
	}
	key := func(isHue bool) func(ui.KeyEvent) bool {
		return func(e ui.KeyEvent) bool {
			step := .01
			if isHue {
				step = 1. / 360
			}
			if e.Shift {
				step *= 10
			}
			switch e.Key {
			case "Left", "Down":
				step = -step
			case "Up", "Right":
			case "Enter":
				finish()
				return true
			default:
				return false
			}
			if isHue {
				adjust(s.hue+step, s.saturation, s.value)
			} else if e.Key == "Up" || e.Key == "Down" {
				adjust(s.hue, s.saturation, s.value+step)
			} else {
				adjust(s.hue, s.saturation+step, s.value)
			}
			return true
		}
	}
	square := ui.Canvas(id+"/square", "Saturation and brightness", func(p *ui.Painter, r ui.Rect) {
		p.ShadeRounded(r, 16, func(u, v, _ float64) color.NRGBA { return spectrum(s.hue, u, 1-v) })
		p.Stroke(r, rgba(0xffffff30), 16, 1)
		x, y := r.X+r.W*s.saturation, r.Y+r.H*(1-s.value)
		colorDisc(p, ui.Rect{X: x - 10.5, Y: y - 10.5, W: 21, H: 21}, s.Value, 3)
	}).Height(150).Role("slider").Description(fmt.Sprintf("%.0f%%, %.0f%%", s.saturation*100, s.value*100)).OnKey(key(false)).OnPointer(drag(false))
	slider := ui.Canvas(id+"/hue", "Hue", func(p *ui.Painter, r ui.Rect) {
		track := ui.Rect{X: r.X, Y: r.Y + (r.H-15)/2, W: r.W, H: 15}
		p.ShadeRounded(track, 7.5, func(u, _, _ float64) color.NRGBA { return spectrum(u, 1, 1) })
		colorDisc(p, ui.Rect{X: r.X + max(0, r.W-22)*s.hue, Y: r.Y + (r.H-22)/2, W: 22, H: 22}, spectrum(s.hue, 1, 1), 3)
	}).Height(36).Role("slider").Description(fmt.Sprintf("%.0f°", s.hue*360)).OnKey(key(true)).OnPointer(drag(true))
	var tools []*ui.Element
	if o.Sample != nil {
		tools = append(tools, t.IconButton(id+"/pick", "Pick screen color", lucide.Must("pipette"), func() {
			if c, ok := o.Sample(); ok {
				pick(c)
			}
		}, ButtonOptions{Size: Small}))
	}
	tools = append(tools, fieldFlex(slider), t.IconButton(id+"/done", "Done", lucide.Must("check"), finish, ButtonOptions{Size: Small}))
	var fields []*ui.Element
	for i, key := range []string{"HEX", "R", "G", "B"} {
		prefix := id + "/" + key
		b := s.channels[i]
		edit := func(v string, commit bool) {
			if !s.Open || s.channels[i] != b {
				return
			}
			c := s.Value
			if i == 0 {
				code := strings.TrimPrefix(strings.TrimSpace(v), "#")
				if commit && len(code) == 3 {
					code = strings.Repeat(code[0:1], 2) + strings.Repeat(code[1:2], 2) + strings.Repeat(code[2:3], 2)
				}
				n, err := strconv.ParseUint(code, 16, 24)
				if err == nil && len(code) == 6 {
					c = rgb(uint32(n))
				}
			} else if n, err := strconv.Atoi(v); err == nil {
				*[]*uint8{&c.R, &c.G, &c.B}[i-1] = uint8(max(0, min(255, n)))
			}
			s.syncColor(c)
			if commit {
				apply(c, -1)
			} else {
				apply(c, i)
			}
		}
		// Leave a little extra space for the insertion caret on narrow panels.
		padding := max(4, 26-4*float64(len(b.String())))
		if i == 0 {
			padding = max(4, 50-4.5*float64(len(b.String())))
		}
		field := ui.Input(prefix+"/input", key, b).FontSize(13).FontWeight(500).InputTextInset(padding).Height(35)
		field.OnTextChange(func(v string) { edit(v, false) }).OnBlur(func() { edit(b.String(), true) }).OnSubmit(func() { edit(b.String(), true); finish() })
		header := ui.Canvas(prefix+"/label", key, func(p *ui.Painter, r ui.Rect) { p.CenteredText(r, key, t.Palette().Ink) }).Height(15).FontSize(11).FontWeight(600)
		group := fieldFlex(ui.Column(prefix, header, t.skin(field, tinyInset, 12)).Gap(5))
		if i == 0 {
			group.Grow(1.95)
		}
		fields = append(fields, group)
	}
	content := []*ui.Element{square, ui.Row(id+"/tools", tools...).Gap(13), ui.Row(id+"/fields", fields...).Gap(7)}
	swatches := o.Swatches
	if swatches == nil {
		for _, v := range []uint32{0xf5efe5, 0xddcfb8, 0xc8a196, 0x9f7060, 0x869075, 0x91aba2, 0x8294ab, 0xa997ae, 0x343332} {
			swatches = append(swatches, rgb(v))
		}
	}
	if len(swatches) > 0 {
		content = append(content, ui.Separator(id+"/line"))
	}
	for start := 0; start < len(swatches); start += 9 {
		var chips []*ui.Element
		for i, c := range swatches[start:min(start+9, len(swatches))] {
			c.A = 255
			chip := ui.Canvas(id+"/preset/"+strconv.Itoa(start+i), colorLabel(c), func(p *ui.Painter, r ui.Rect) {
				colorDisc(p, inset(r, 3), c, 1)
				if c == s.Value {
					p.Stroke(r, t.Palette().Ink, r.H/2, 2)
				}
			}).Width(31).Height(31).OnActivate(func() { pick(c) }).Role("button").Checked(c == s.Value)
			chips = append(chips, chip)
		}
		content = append(content, ui.Row(id+"/presets/"+strconv.Itoa(start), chips...).Gap(.75))
	}
	pop := ui.Popover(id+"/popup", trigger.ID(), true, cancel, content...).Padding(15).Gap(13).Width(316).Label(label).OverlayLayout(ui.OverlayLayout{Gap: 8}).AutoFocus(square.ID())
	return ui.Column(id, trigger, t.skin(pop, floating, 28)).Gap(0).Width(136)
}
