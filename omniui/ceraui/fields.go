package ceraui

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/icon"
	"github.com/herlanai/omnigo/omniui/icon/lucide"
)

func fieldBox(left, right float64) ui.BoxLayout {
	return ui.BoxLayout{PaddingSet: true, PaddingLeft: left, PaddingRight: right, AlignItems: ui.BoxCenter}
}

func fieldIcon(id, name string, size float64) *ui.Element {
	return ui.Icon(id, "", lucide.Must(name), ui.IconOptions{Size: size, StrokeWidth: 1.8})
}

func fieldFlex(e *ui.Element) *ui.Element {
	return e.BoxLayout(ui.BoxLayout{FlexBasisZero: true}).Grow(1)
}

// The caret and accessory controls share the surrounding socket's focus ring.
func (t Theme) fieldSocket(e *ui.Element, radius float64) *ui.Element {
	return e.FocusRing(false).WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
		r := radius
		if r < 0 {
			r = a.Bounds.H / 2
		}
		opacity := 1.
		if a.Disabled {
			opacity = .52
		}
		t.drawMaterial(p, a.Bounds, socket, r, opacity, 1)
		if a.Invalid {
			p.Stroke(a.Bounds, t.Palette().Error, r, 2)
		} else if a.FocusWithin && !a.Disabled {
			p.Stroke(a.Bounds, t.Palette().AccentInk, r, 2)
		}
		return true
	}, false)
}

func (t Theme) Field(id, label string, control *ui.Element, hint, message string) *ui.Element {
	if message != "" {
		hint = message
	}
	control.ControlLabel(label).Invalid(message != "")
	if hint != "" {
		control.Description(hint)
	}
	children := []*ui.Element{ui.Row(id+"/title", ui.Label(id+"/label", label).TextColor(t.Palette().Ink)).BoxLayout(fieldBox(4, 4)), control}
	if hint != "" {
		text := ui.Text(id+"/message", hint).FontSize(12).FontWeight(500).TextColor(alpha(t.Palette().Ink, .84)).Wrap(true)
		if message != "" {
			text.Role("alert").TextColor(t.Palette().Error)
		}
		children = append(children, ui.Row(id+"/caption", text.Grow(1)).BoxLayout(fieldBox(4, 4)))
	}
	return ui.Column(id, children...).Gap(8).Label(label).Role("group")
}

// InputOptions enriches an input without splitting selection, IME or undo state.
// If adornments are supplied the input ID is id+"/input" inside a focus-forwarding row.
type InputOptions struct {
	Leading, Trailing *ui.Element
	Placeholder       string
	OnChange          func(string)
	OnKey             func(ui.KeyEvent) bool
}

func fieldOpts(opts []InputOptions) InputOptions {
	if len(opts) > 0 {
		return opts[0]
	}
	return InputOptions{}
}
func (t Theme) Input(id, label string, b *ui.TextBuffer, opts ...InputOptions) *ui.Element {
	return t.entry(id, label, b, fieldOpts(opts), false)
}
func (t Theme) entry(id, label string, b *ui.TextBuffer, o InputOptions, password bool) *ui.Element {
	group := o.Leading != nil || o.Trailing != nil
	inputID := id
	if group {
		inputID += "/input"
	}
	input := ui.Input(inputID, label, b).Placeholder(o.Placeholder).OnTextChange(o.OnChange).OnKey(o.OnKey).Height(46).FontWeight(500).Password(password).InputTextInset(16).TextColor(t.Palette().Ink)
	if !group {
		return t.skin(input, socket, 18).Width(238)
	}
	input.InputTextInset(0).FocusRing(false)
	children := []*ui.Element{}
	if o.Leading != nil {
		children = append(children, o.Leading)
	}
	children = append(children, fieldFlex(t.skin(input, transparent, 0)))
	right := 16.
	if o.Trailing != nil {
		children = append(children, o.Trailing)
		right = 6
	}
	e := ui.Row(id, children...).Height(46).Width(238).Gap(9).Label(label).Role("group").BoxLayout(fieldBox(16, right)).OnActivate(nil).FocusTarget(inputID)
	return t.fieldSocket(e, 18)
}
func (t Theme) Textarea(id, label string, b *ui.TextBuffer, opts ...InputOptions) *ui.Element {
	o := fieldOpts(opts)
	e := ui.Textarea(id, label, b).FontWeight(500).Placeholder(o.Placeholder).OnTextChange(o.OnChange).OnKey(o.OnKey).Width(238).Height(84).InputTextInset(16).TextColor(t.Palette().Ink)
	return t.skin(e, socket, 18)
}
func (t Theme) SearchInput(id, label string, b *ui.TextBuffer, opts ...InputOptions) *ui.Element {
	o := fieldOpts(opts)
	if o.Leading == nil {
		o.Leading = fieldIcon(id+"/search", "search", 19)
	}
	if o.Trailing == nil && b.String() != "" {
		o.Trailing = t.IconButton(id+"/clear", "Clear search", lucide.Must("x"), func() {
			b.Set("")
			if o.OnChange != nil {
				o.OnChange("")
			}
		}, ButtonOptions{Variant: Ghost, Size: Small})
	}
	return t.entry(id, label, b, o, false)
}

// PasswordInput uses baseui's password mode, including clipboard and
// accessibility protection. Keep both b and visible across view rebuilds.
func (t Theme) PasswordInput(id, label string, b *ui.TextBuffer, visible *bool, opts ...InputOptions) *ui.Element {
	o := fieldOpts(opts)
	name, glyph := "Show password", passwordEye
	if *visible {
		name, glyph = "Hide password", passwordSlash
	}
	o.Trailing = t.IconButton(id+"/visibility", name, glyph, func() { *visible = !*visible }, ButtonOptions{Variant: Ghost, Size: Small})
	return t.entry(id, label, b, o, !*visible)
}

const eyeFrame = `<svg viewBox="0 0 24 24" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" fill="none"><path d="M1.7 12 C7 2 17 2 22.3 12 C17 22 7 22 1.7 12 Z"/><circle cx="12" cy="12" r="3.1"/>`

var (
	passwordEye   = icon.MustParseSVG([]byte(eyeFrame + `</svg>`))
	passwordSlash = icon.MustParseSVG([]byte(eyeFrame + `<path d="M4 3 L20 21"/></svg>`))
)

// FileInputOptions delegates file selection to the host. Only the supplied display
// names are shown; the control never reads the files or sends them anywhere.
type FileInputOptions struct {
	Names                   []string
	ButtonLabel, EmptyLabel string
	Chinese                 bool
	OnChoose                func()
}

func fieldLang(chinese bool, en, zh string) string {
	if chinese {
		return zh
	}
	return en
}
func (t Theme) FileInput(id, label string, o FileInputOptions) *ui.Element {
	button := o.ButtonLabel
	if button == "" {
		button = fieldLang(o.Chinese, "Choose file", "选择文件")
	}
	name := o.EmptyLabel
	pal := t.Palette()
	fg := pal.Ink
	switch len(o.Names) {
	case 0:
		fg = pal.Muted
		if name == "" {
			name = fieldLang(o.Chinese, "No file selected", "未选择文件")
		}
	case 1:
		name = o.Names[0]
	default:
		name = fmt.Sprintf(fieldLang(o.Chinese, "%d files selected", "已选择 %d 个文件"), len(o.Names))
	}
	icon := ui.Icon(id+"/folder", "", lucide.Must("folder-open"), ui.IconOptions{Size: 16, Color: pal.OnAccent, StrokeWidth: 1.7})
	pick := ui.Row(id+"/button", icon, ui.Label(id+"/action", button).FontWeight(600).TextColor(pal.OnAccent)).Gap(7).BoxLayout(fieldBox(19, 19)).Height(42)
	row := ui.Row(id, t.skin(pick, actionFill, -1), fieldFlex(ui.Text(id+"/name", name).TextColor(fg).Height(42))).Gap(13).BoxLayout(fieldBox(6, 14)).Height(54).OnActivate(o.OnChoose).Label(label).Description(name).Role("button")
	return t.skin(row, socket, -1)
}

// PinInput follows baseui.InputOTP's 1..32 digit contract. Zero selects four
// cells. Use a dedicated digit-only buffer so undo cannot introduce invalid text.
func (t Theme) PinInput(id, label string, b *ui.TextBuffer, length int) *ui.Element {
	if length == 0 {
		length = 4
	}
	return ui.InputOTP(id, label, b, length).Width(float64(length)*48).Height(50).Placeholder("·").FontSize(20).FontWeight(500).FocusRing(false).WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
		r := a.Bounds
		dx := min(1.5, r.W/12)
		r.X += dx
		r.W -= 2 * dx
		opacity := 1.
		if a.Disabled {
			opacity = .52
		}
		t.drawMaterial(p, r, socket, 14, opacity, 1)
		if a.Focused || a.Invalid {
			fg := t.Palette().AccentInk
			if a.Invalid {
				fg = t.Palette().Error
			}
			p.Stroke(r, fg, 14, 2)
		}
		return true
	}, false)
}

// NumberFieldState preserves a partially typed number until Enter or blur.
// Assign Value to replace the current value from the application.
type NumberFieldState struct {
	Value float64
	draft *ui.TextBuffer
	last  float64
}

// NumberFieldOptions uses an inclusive range. If both limits are zero the
// range defaults to all finite float64 values. A zero Step means one.
type NumberFieldOptions struct {
	Min, Max, Step float64
	OnChange       func(float64)
}

func (t Theme) NumberField(id, label string, s *NumberFieldState, o NumberFieldOptions) *ui.Element {
	if o.Min == 0 && o.Max == 0 {
		o.Min, o.Max = -math.MaxFloat64, math.MaxFloat64
	}
	if o.Step == 0 {
		o.Step = 1
	}
	if o.Min > o.Max || o.Step <= 0 || math.IsNaN(o.Min) || math.IsNaN(o.Max) || math.IsNaN(o.Step) || math.IsNaN(s.Value) || math.IsInf(o.Min, 0) || math.IsInf(o.Max, 0) || math.IsInf(o.Step, 0) || math.IsInf(s.Value, 0) {
		panic("ceraui: invalid number field")
	}
	format := func(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
	if s.draft == nil || s.last != s.Value {
		s.draft = ui.NewTextBuffer(format(s.Value))
		s.last = s.Value
	}
	apply := func(v float64, normalize bool) {
		v = max(o.Min, min(o.Max, v))
		changed := s.Value != v
		s.Value, s.last = v, v
		if normalize && s.draft.String() != format(v) {
			s.draft.Set(format(v))
		}
		if changed && o.OnChange != nil {
			o.OnChange(v)
		}
	}
	step := func(direction float64) {
		v := s.Value + direction*o.Step
		if !math.IsInf(v, 0) {
			v, _ = strconv.ParseFloat(strconv.FormatFloat(v, 'g', 12, 64), 64)
		}
		apply(v, true)
	}
	parse := func(text string) (float64, bool) {
		v, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
		return v, err == nil && !math.IsInf(v, 0) && !math.IsNaN(v)
	}
	commit := func() {
		v, ok := parse(s.draft.String())
		if !ok {
			v = s.Value
		}
		apply(v, true)
	}
	input := ui.Input(id+"/input", label, s.draft).Height(42).Role("spinbutton").FontSize(17).FontWeight(500).TextColor(t.Palette().Ink)
	// Keep the amount near the centre of the 62 DIP number column.
	input.InputTextInset(max(0, 30-5*float64(len(s.draft.String())))).OnBlur(commit).OnTextChange(func(text string) {
		if v, ok := parse(text); ok && v >= o.Min && v <= o.Max {
			apply(v, false)
		}
	}).OnKey(func(e ui.KeyEvent) bool {
		if s.draft.Composition() != "" {
			return false
		}
		switch e.Key {
		case "Up":
			step(1)
		case "Down":
			step(-1)
		case "Enter":
			commit()
		case "Escape":
			s.draft.Set(format(s.Value))
		default:
			return false
		}
		return true
	})
	decrease := t.IconButton(id+"/decrease", "Decrease", lucide.Must("minus"), func() { step(-1) }, ButtonOptions{Variant: Ghost}).Disabled(s.Value <= o.Min)
	increase := t.IconButton(id+"/increase", "Increase", lucide.Must("plus"), func() { step(1) }, ButtonOptions{Variant: Ghost}).Disabled(s.Value >= o.Max)
	root := ui.Row(id, decrease, fieldFlex(t.skin(input.FocusRing(false), transparent, 0)), increase).Height(50).Width(158).Gap(2).BoxLayout(fieldBox(4, 4)).Label(label).Role("group")
	return t.fieldSocket(root, -1)
}

func (t Theme) ScrollArea(id string, state *ui.ScrollState, children ...*ui.Element) *ui.Element {
	e := ui.ScrollArea(id, state, children...).Height(220).Gap(8).OverlayScrollbars(true).BoxLayout(ui.BoxLayout{
		PaddingSet: true, PaddingLeft: 22, PaddingRight: 6, PaddingTop: 15, PaddingBottom: 15,
	})
	return t.skin(e, t.finish(panel), 26)
}
