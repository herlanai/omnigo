package baseui

import (
	"math"
	"strings"
)

// InputOTP presents one logical text input as digit cells. The shared buffer
// retains selection/undo/IME semantics; only ASCII digits are accepted on input.
// Initial content must contain at most length digits. Length is 1..32.
// WithSurfacePainter paints each cell background separately. Focused marks
// the caret cell. Placeholder, when set, is drawn in each unoccupied cell.
func InputOTP(id, label string, buffer *TextBuffer, length int) *Element {
	if length < 1 || length > 32 {
		panic("baseui: OTP length must be 1..32")
	}
	e := Input(id, label, buffer)
	e.otpLength = length
	e.width = float64(length) * 40
	e.height = 40
	return e
}
func digits(text string) string {
	var b strings.Builder
	for _, r := range text {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}
func (s *Surface) replaceInput(e *Element, text string) {
	if e.inputMethod {
		e.buffer.CancelComposition()
		e.buffer.Set("")
		if e.onText != nil {
			if id := e.onText(text, s.now); id != "" {
				s.Focus(id)
			}
		}
		return
	}
	if e.codeConfig != nil && e.codeConfig.OnTextInput != nil && e.codeConfig.OnTextInput(text) {
		return
	}
	if e.kind == InputKind {
		text = strings.ReplaceAll(strings.ReplaceAll(text, "\n", ""), "\r", "")
	}
	limit := e.buffer.Limit
	if e.otpLength > 0 {
		filtered := digits(text)
		if text != "" && filtered == "" {
			return
		}
		text = filtered
		if limit <= 0 || limit > e.otpLength {
			limit = e.otpLength
		}
	}
	var before string
	if e.onChange != nil {
		before = e.buffer.String()
	}
	e.buffer.replace(text, limit)
	if e.onChange != nil && before != e.buffer.String() {
		e.onChange(e.buffer.String())
	}
}

// Split the inter-cell gap evenly across adjacent hit targets. The first
// and last painted edges coincide with the input bounds at every width.
func otpGeometry(r Rect, n int) (pitch, gap float64) {
	gap = min(4, r.W/float64(n)/3)
	return (r.W + gap) / float64(n), gap
}
func otpIndex(r Rect, n int, x float64) int {
	pitch, gap := otpGeometry(r, n)
	if pitch <= 0 {
		return 0
	}
	return max(0, min(n, int(math.Floor((x-r.X+gap/2)/pitch))))
}
func (s *Surface) drawOTP(p *Painter, item entry) {
	e, r, t := item.element, item.bounds, s.theme
	b := e.buffer
	anchor, caret := b.Selection()
	cellW, gap := otpGeometry(r, e.otpLength)
	radius := min(8, t.Radius*.5)
	fg, border := t.Text, t.Border
	if item.disabled {
		fg = blend(fg, t.Background, .5)
	}
	if e.invalid {
		border = t.Danger
	}
	baseline := r.Y + (r.H-float64(s.face.Metrics().Height.Ceil()))/2 + float64(s.face.Metrics().Ascent.Ceil())
	if e.surfacePainter != nil && containsFace(item.clip, r) {
		p.decorationClip = item.paintClip
	}
	for i := range e.otpLength {
		cell := Rect{r.X + float64(i)*cellW, r.Y, max(0, cellW-gap), r.H}
		selected := i >= min(anchor, caret) && i < max(anchor, caret)
		focused := s.focus == e.id && !item.disabled && i == min(caret, e.otpLength-1)
		custom := e.surfacePainter != nil && e.surfacePainter(p, SurfaceAppearance{
			Kind: e.kind, Part: SurfaceBody, First: i == 0, Bounds: cell, Radius: radius, Fill: t.Surface, Border: border,
			Focused: focused, Selected: selected, Disabled: item.disabled, ReadOnly: e.readOnly, Invalid: e.invalid,
		})
		if !custom {
			p.Fill(cell, t.Surface, radius)
			p.Stroke(cell, border, radius, 1)
		}
		if selected {
			p.Fill(cell.inset(2), t.Selection, max(0, radius-2))
		}
		if i < len(b.String()) {
			text := string(b.String()[i])
			p.Text(cell.X+(cell.W-s.textWidth(text))/2, baseline, text, fg)
		} else if e.placeholder != "" && !focused {
			p.CenteredText(cell, e.placeholder, fg)
		}
		if focused {
			focus := t.Focus
			if e.invalid {
				focus = t.Danger
			}
			if !custom || !e.suppressFocusRing {
				p.Stroke(cell, focus, radius, 2)
			}
			if b.composition != "" {
				old := p.clip
				p.clip = intersect(p.clip, cell.inset(3))
				p.Text(cell.X+4, baseline, b.composition, fg)
				p.clip = old
				p.Line(cell.X+4, baseline+2, cell.X+cell.W-4, baseline+2, 1, focus)
			} else if !e.readOnly && caret < len(b.String())+1 && caret < e.otpLength {
				x := cell.X + cell.W/2
				if caret < len(b.String()) {
					x = cell.X + 4
				}
				p.Fill(Rect{x, r.Y + 10, 1, r.H - 20}, focus, 0)
			}
		}
	}
}
func (s *Surface) selectOTP(item entry, x float64, extend bool) {
	b := item.element.buffer
	caret := min(len(b.String()), otpIndex(item.bounds, item.element.otpLength, x))
	anchor := caret
	if extend {
		anchor = b.anchor
	}
	b.Select(anchor, caret)
}
