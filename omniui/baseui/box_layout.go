package baseui

import "image/color"

// BoxAlignment places children along an axis; Stretch uses their natural
// width/height unless a child requests FillWidth or FillHeight.
type BoxAlignment uint8

const (
	BoxStart BoxAlignment = iota
	BoxCenter
	BoxEnd
)

// BoxLayout is copied into the immutable element description on Mount.
// Absolute children remain clipped by their parent and are laid out after flow
// children, allowing compact close buttons without disturbing tab sizing.
type BoxLayout struct {
	FlexBasisZero                                        bool
	MinWidth, MaxWidth                                   float64
	FillWidth, FillHeight                                bool
	AlignItems, Justify                                  BoxAlignment
	Absolute                                             bool
	Top, Left, Right                                     float64
	RightSet                                             bool
	PaddingTop, PaddingRight, PaddingBottom, PaddingLeft float64
	PaddingSet                                           bool
}

func (e *Element) BoxLayout(v BoxLayout) *Element   { e.boxLayout = &v; return e }
func (e *Element) TextColor(c color.NRGBA) *Element { e.textColor = &c; return e }
func (e *Element) MaxLines(n int) *Element          { e.maxLines = n; return e }
func isAbsolute(e *Element) bool                    { return e.boxLayout != nil && e.boxLayout.Absolute }
func contentRect(e *Element, r Rect) Rect {
	if b := e.boxLayout; b != nil && b.PaddingSet {
		return Rect{r.X + b.PaddingLeft, r.Y + b.PaddingTop, max(0, r.W-b.PaddingLeft-b.PaddingRight), max(0, r.H-b.PaddingTop-b.PaddingBottom)}
	}
	r = r.inset(e.padding)
	r.X += e.paddingX
	r.W = max(0, r.W-2*e.paddingX)
	return r
}

func horizontalPadding(e *Element) float64 {
	if b := e.boxLayout; b != nil && b.PaddingSet {
		return b.PaddingLeft + b.PaddingRight
	}
	return 2 * (e.padding + e.paddingX)
}
func verticalPadding(e *Element) float64 {
	if b := e.boxLayout; b != nil && b.PaddingSet {
		return b.PaddingTop + b.PaddingBottom
	}
	return 2 * e.padding
}

// RevealChild scrolls the named descendant into its enclosing scroll view on
// the next Mount, without stealing keyboard focus.
func (e *Element) RevealChild(id string) *Element { e.revealChild = id; return e }

// Cursor sets the cursor shown over this element.
func (e *Element) Cursor(name string) *Element { e.cursor = name; return e }
func (e *Element) Scrollbars(visible, keep bool) *Element {
	e.hideScrollbars = !visible
	e.keepScrollbars = keep
	return e
}

// Cursor reports the actual native hit target or active split drag.
func (s *Surface) Cursor() string {
	id := s.hover
	if s.splitDrag != "" {
		id = s.splitDrag
	}
	if i, ok := s.index[id]; ok {
		entry := s.entries[i]
		e := entry.element
		if entry.disabled || (e.split != nil && e.readOnly) {
			return ""
		}
		if e.cursor != "" {
			return e.cursor
		}
		if e.split != nil {
			if e.vertical {
				return "resize-ns"
			}
			return "resize-ew"
		}
		if e.buffer != nil {
			return "text"
		}
		if e.activate != nil {
			return "pointer"
		}
	}
	return ""
}

// HitTest reports the enabled native input target at surface coordinates.
func (s *Surface) HitTest(x, y float64) string { return s.hit(x, y) }

// OnActivate makes a composed element actionable by pointer and keyboard.
func (e *Element) OnActivate(fn func()) *Element {
	e.activate = fn
	if e.onKey == nil {
		e.onKey = func(KeyEvent) bool { return false }
	}
	return e
}

func (e *Element) StickyTop() *Element { e.stickyTop = true; return e }

// VisibleBounds reports the clipped area used for actual painting/hit testing.
func (s *Surface) VisibleBounds(id string) (Rect, bool) {
	i, ok := s.index[id]
	if !ok {
		return Rect{}, false
	}
	return s.entries[i].clip, true
}

func (e *Element) FontFamily(f string) *Element { e.fontFamily = f; return e }
func (e *Element) Clip() *Element               { e.clipContent = true; return e }
func (e *Element) Expanded(v bool) *Element     { e.expanded = v; return e }
func (e *Element) Checked(v bool) *Element      { e.checked = v; return e }

// ControlLabel names the primary interactive control inside a composite.
func (e *Element) ControlLabel(label string) *Element {
	for _, role := range []string{"combobox", "textbox", "button"} {
		var visit func(*Element) bool
		visit = func(n *Element) bool {
			if n.role == role {
				n.label = label
				return true
			}
			for _, child := range n.children {
				if visit(child) {
					return true
				}
			}
			return false
		}
		if visit(e) {
			return e
		}
	}
	e.label = label
	return e
}

// StrokeEdges paints independent top/right/bottom/left borders, inset inside
// the box. Rounded corners constrain the border's painted area.
func (p *Painter) StrokeEdges(r Rect, c color.NRGBA, widths [4]float64, radius float64) {
	if widths[0] == widths[1] && widths[1] == widths[2] && widths[2] == widths[3] {
		if widths[0] > 0 {
			p.Stroke(r, c, radius, widths[0])
		}
		return
	}
	edges := []Rect{{r.X, r.Y, r.W, widths[0]}, {r.X + r.W - widths[1], r.Y, widths[1], r.H}, {r.X, r.Y + r.H - widths[2], r.W, widths[2]}, {r.X, r.Y, widths[3], r.H}}
	for i, edge := range edges {
		if widths[i] > 0 {
			q := *p
			q.clip = intersect(q.clip, edge)
			q.Stroke(r, c, radius, widths[i])
		}
	}
}

// InFlow removes only absolute positioning when a decoration wrapper takes over
// the original element's outer placement; internal padding and sizing survive.
func (e *Element) InFlow() *Element {
	if e.boxLayout != nil {
		layout := *e.boxLayout
		layout.Absolute = false
		e.boxLayout = &layout
	}
	return e
}
