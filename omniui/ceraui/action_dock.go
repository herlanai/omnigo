package ceraui

import (
	"fmt"
	"math"
	"strconv"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/icon/lucide"
)

type ActionDockItem struct {
	Value, Label string
	Icon         ui.IconSource
	Badge        int
}
type ActionDockOptions struct {
	Width              float64
	Value, ActionLabel string
	OnChange           func(string)
	OnAction           func()
}

func absolute(e *ui.Element, x, y, w, h float64) *ui.Element {
	return e.Width(w).Height(h).BoxLayout(ui.BoxLayout{Absolute: true, Left: x, Top: y})
}
func middle(r ui.Rect, w, h float64) ui.Rect {
	return ui.Rect{X: r.X + (r.W-w)/2, Y: r.Y + (r.H-h)/2, W: w, H: h}
}

// ActionDock reserves the protruding key's space at the top of the element.
// Keyboard navigation moves focus independently of activation.
func (t Theme) ActionDock(id string, items []ActionDockItem, o ActionDockOptions) *ui.Element {
	w := o.Width
	if w <= 0 {
		w = 380
	}
	h := min(88, max(46, w*.1737))
	side := (len(items) + 1) / 2
	inner := w * .984
	slot := inner / float64(2*max(2, side)+1)
	d := min(.94*slot, max(42, min(82, w*.163)))
	rise := max(0, d*.9-h/2)
	v := o.Value
	if v == "" && len(items) > 0 {
		v = items[0].Value
	}
	palette := t.Palette()
	nodes := make([]*ui.Element, len(items)+1)
	order := make([]Choice, len(nodes))
	place := func(i int, e *ui.Element) *ui.Element {
		order[i].Value = e.ID()
		nodes[i] = e.OnKey(func(ev ui.KeyEvent) bool {
			n := stepChoice(ev, order, i)
			if n < 0 {
				return false
			}
			ev.RequestFocus(order[n].Value)
			return true
		})
		return e
	}
	label := o.ActionLabel
	if label == "" {
		label = "Add"
	}
	center := ui.Button(id+"/action", "", o.OnAction).Label(label).Variant(ui.Ghost).AnimateSurface(true)
	place(side, absolute(center, (w-d)/2, 0, d, d)).WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
		r := inset(a.Bounds, .03*d*a.Pressure)
		bright := 1.
		if a.Hovered {
			bright = 1.05
		}
		t.drawMaterial(p, r, dockAction, -1, 1, bright)
		_ = p.Icon(lucide.Plus(), middle(r, .4*d, .4*d), palette.Ink, 2)
		return true
	}, false)
	for i, it := range items {
		pos, index, count, left := i, i, side, w*.008
		if i >= side {
			pos++
			index -= side
			count = len(items) - side
			left = (w + slot) / 2
		}
		itemWidth := (inner - slot) / 2 / float64(count)
		selected := it.Value == v
		e := ui.Button(id+"/item/"+it.Value, "", func() {
			if o.OnChange != nil {
				o.OnChange(it.Value)
			}
		}).Label(it.Label).Variant(ui.Ghost).FocusGroup("", selected)
		if it.Badge > 0 {
			e.Description(strconv.Itoa(it.Badge))
		}
		place(pos, absolute(e, left+float64(index)*itemWidth, rise+.045*h, itemWidth, h*.91)).WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
			r := a.Bounds
			ink := palette.Muted
			weight := 500
			if selected || a.Hovered || a.Focused {
				ink = palette.Ink
			}
			if selected {
				weight = 600
			}
			fs := min(13, max(9, w*.0266))
			is := min(25, max(15, w*.05))
			gap := min(5, max(2, w*.0085))
			box := middle(r, r.W, is+gap+fs*1.15)
			box.Y += .0025 * w
			if it.Icon != nil {
				_ = p.Icon(it.Icon, ui.Rect{X: box.X + (box.W-is)/2, Y: box.Y, W: is, H: is}, ink, 1.65)
			}
			text := ui.Rect{X: r.X + .03*r.W, Y: box.Y + is + gap - 2, W: r.W * .94, H: fs*1.15 + 4}
			p.WithFont(fs, weight, func(q *ui.Painter) { q.CenteredText(text, it.Label, ink) })
			if it.Badge > 0 {
				count := fmt.Sprint(it.Badge)
				if it.Badge > 99 {
					count = "99+"
				}
				width := max(fs*1.86, float64(len(count)+1)*fs*.65)
				b := ui.Rect{X: r.X + r.W*.89 - width, Y: r.Y + r.H*.06, W: width, H: fs * 1.86}
				p.Fill(b, palette.Ink, b.H/2)
				p.WithFont(fs*.95, 600, func(q *ui.Painter) { q.CenteredText(b, count, palette.Page) })
			}
			return true
		}, false)
	}
	return ui.Row(id, nodes...).Width(w).Height(h+rise).Role("navigation").AnimateSurface(true).WithSurfacePainter(func(p *ui.Painter, a ui.SurfaceAppearance) bool {
		r := a.Bounds
		r.Y += rise
		r.H = h
		t.paint(p, r, dockRim, -1)
		t.paint(p, inset(r, .0096*w), dockWell, -1)
		if a.Indicator.W > 0 {
			selected := middle(a.Indicator, math.Min(.161*w, slot), .79*h)
			t.paint(p, selected, dockSelection, -1)
		}
		return true
	}, false)
}
