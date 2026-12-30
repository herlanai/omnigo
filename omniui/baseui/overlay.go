package baseui

// Placement chooses the preferred anchor edge; panels flip and clamp at the
// viewport boundary. All positions are logical pixels.
type Placement uint8

// OverlayLayout configures popover attachment or docks a custom Modal. Gap
// separates a popup from its anchor. Align positions it on the other axis,
// respecting the anchor's text direction for Above/Below. A docked modal
// leaves Inset DIP at the viewport edges. Left and right panels fill the
// available height, while top and bottom panels keep their measured width.
type OverlayLayout struct {
	Align BoxAlignment
	Gap   float64
	Sheet bool
	Side  Side
	Inset float64
}

// OverlayLayout opts into explicit overlay sizing. Unconfigured popovers
// retain their start alignment and 4 DIP gap. A Drawer also accepts an
// explicit bottom Sheet layout to center an inset, width-limited panel.
// Its default full-width placement and drag-to-dismiss behavior are preserved.
// On a Select, Combobox or enclosing field, the listbox matches the width
// and placement of that field. The inner editor remains the focus anchor.
func (e *Element) OverlayLayout(layout OverlayLayout) *Element {
	e.overlayLayout = &layout
	return e
}

const (
	Below Placement = iota
	Above
	Beside
)

type deferredOverlay struct {
	element       *Element
	disabled      bool
	modal, parent string
}
type focusLayer struct{ id, returnTo string }

func overlay(e *Element) bool { return e.kind == ModalKind || e.kind == PopupKind }

// Popover is a Go-painted, anchored focus scope. Outside presses and Escape
// dismiss it without activating controls behind it. Anchor IDs must exist.
func Popover(id, anchor string, open bool, close func(), children ...*Element) *Element {
	e := Card(id, children...).Width(288).Padding(12).Gap(8).Hidden(!open)
	e.kind = PopupKind
	e.anchor = anchor
	e.activate = close
	e.role = "dialog"
	e.dismissOutside = true
	return e
}
func (e *Element) Placement(p Placement) *Element { e.placement = p; return e }
func (e *Element) AutoFocus(id string) *Element   { e.autoFocus = id; return e }
func (s *Surface) deferOverlay(e *Element, disabled bool, modal, parent string) {
	if !e.hidden && !disabled && !e.disabled {
		s.overlays = append(s.overlays, deferredOverlay{e, disabled, modal, parent})
	}
}
func (s *Surface) relayout() {
	// Relayout runs only after visible state changed; measurement results from
	// the previous pass are stale and the host must repaint.
	if len(s.selections) > 0 {
		defer s.pruneSelections()
	}
	if s.press.id != "" {
		defer s.prunePress()
	}
	clear(s.measures)
	s.touch()
	previous := s.entries
	s.entries = s.entries[:0]
	// A smaller view must release the old tail's callbacks, text buffers
	// and native handles even if the backing array is reused indefinitely.
	defer func() {
		if n := len(s.entries); n < len(previous) {
			clear(previous[n:])
		}
	}()
	s.hasBuffer = false
	s.nativeIndices = s.nativeIndices[:0]
	s.frameCandidates.frames = s.frameCandidates.frames[:0]
	s.frameCandidates.animations = s.frameCandidates.animations[:0]
	s.frameCandidates.notifications = s.frameCandidates.notifications[:0]
	clear(s.index)
	s.overlays = nil
	s.hoverCandidates = nil
	s.layers = nil
	s.modal = ""
	if s.root == nil {
		return
	}
	bounds := Rect{W: float64(s.width), H: float64(s.height)}
	if s.root.width > 0 {
		bounds.W = min(bounds.W, s.root.width)
	}
	if s.root.height > 0 {
		bounds.H = min(bounds.H, s.root.height)
	} else if s.root.kind == AspectKind {
		bounds.H = min(bounds.H, bounds.W/s.root.ratio)
	}
	s.layout(s.root, bounds, bounds, false, "", "")
	pending := s.overlays
	hoverSeen := map[string]bool{}
	for len(pending) > 0 {
		s.overlays = nil
		remaining := []deferredOverlay{}
		progressed := false
		for _, o := range pending {
			e := o.element
			if e.hoverOptions != nil {
				if !hoverSeen[e.id] {
					s.hoverCandidates = append(s.hoverCandidates, e)
					hoverSeen[e.id] = true
				}
				state := s.hoverStates[e.id]
				if state == nil || !state.open {
					continue
				}
			}
			if e.kind == PopupKind {
				if _, ready := s.index[e.anchor]; !ready {
					remaining = append(remaining, o)
					continue
				}
			}
			s.placing = e.id
			s.layout(e, Rect{}, Rect{W: float64(s.width), H: float64(s.height)}, o.disabled, o.modal, o.parent)
			progressed = true
		}
		pending = append(remaining, s.overlays...)
		if !progressed {
			break
		}
	}
	s.placing = ""
}
func (s *Surface) placeOverlay(e *Element) (Rect, bool) {
	viewport := Rect{W: float64(s.width), H: float64(s.height)}
	opts := e.overlayLayout
	if e.kind == ModalKind && e.notifications == nil && opts != nil && opts.Sheet &&
		(!e.sheet || e.drawer != nil && opts.Side == Bottom) {
		inset := min(opts.Inset, min(viewport.W, viewport.H)/2)
		area := viewport.inset(inset)
		w, h := s.measure(e, area.W)
		area.W = min(area.W, w)
		switch opts.Side {
		case Right:
			area.X = viewport.W - area.W - inset
		case Top, Bottom:
			area.H = min(area.H, h)
			area.X = (viewport.W - area.W) / 2
			if opts.Side == Bottom {
				area.Y = viewport.H - inset - area.H
				if e.drawer != nil {
					area.Y += e.drawer.offset
				}
			}
		}
		return area, true
	}
	screen := viewport.inset(8)
	w, h := s.measure(e, screen.W)
	w = min(w, screen.W)
	h = min(h, screen.H)
	if e.notifications != nil {
		return Rect{screen.X + screen.W - w, screen.Y + screen.H - h, w, h}, true
	}
	if e.kind == ModalKind && e.sheet {
		full := Rect{W: float64(s.width), H: float64(s.height)}
		switch e.side {
		case Left:
			full.W = min(w, full.W*.8)
		case Right:
			full.W = min(w, full.W*.8)
			full.X = float64(s.width) - full.W
		case Top:
			full.H = min(h, full.H*.8)
		case Bottom:
			full.H = min(h, full.H*.8)
			full.Y = float64(s.height) - full.H
		}
		if e.drawer != nil {
			full.Y += e.drawer.offset
		}
		return full, true
	}
	if e.kind == ModalKind {
		return Rect{screen.X + (screen.W-w)/2, screen.Y + (screen.H-h)/2, w, h}, true
	}
	i, ok := s.index[e.anchor]
	if !ok {
		return Rect{}, false
	}
	a := s.entries[i]
	if a.clip.W <= 0 || a.clip.H <= 0 || a.disabled {
		return Rect{}, false
	}
	if e.role == "listbox" && e.menuStyled {
		w = min(screen.W, max(w, a.bounds.W))
		// A composite field can include a leading icon, padding, or a
		// separate disclosure button outside its focusable text control.
		for parent := a.parent; opts == nil && parent != ""; {
			host := s.entries[s.index[parent]]
			if overlay(host.element) {
				break
			}
			if layout := host.element.overlayLayout; layout != nil && !layout.Sheet {
				opts, a = layout, host
				w = min(screen.W, host.bounds.W)
			}
			parent = host.parent
		}
	}
	gap, align := 4., 0.
	if opts != nil {
		gap, align = opts.Gap, float64(opts.Align)/2
	}
	if a.rtl && e.placement != Beside {
		align = 1 - align
	}
	x, y := a.bounds.X+(a.bounds.W-w)*align, a.bounds.Y+a.bounds.H+gap
	if e.pointAnchor {
		x = a.bounds.X + e.pointX
		y = a.bounds.Y + e.pointY
		return Rect{max(screen.X, min(x, screen.X+screen.W-w)), max(screen.Y, min(y, screen.Y+screen.H-h)), w, h}, true
	}
	switch e.placement {
	case Above:
		y = a.bounds.Y - h - gap
		if y < screen.Y {
			y = a.bounds.Y + a.bounds.H + gap
		}
	case Beside:
		x = a.bounds.X + a.bounds.W + gap
		y = a.bounds.Y + (a.bounds.H-h)*align
		if x+w > screen.X+screen.W {
			x = a.bounds.X - w - gap
		}
	default:
		if y+h > screen.Y+screen.H && a.bounds.Y-h-gap >= screen.Y {
			y = a.bounds.Y - h - gap
		}
	}
	return Rect{max(screen.X, min(x, screen.X+screen.W-w)), max(screen.Y, min(y, screen.Y+screen.H-h)), w, h}, true
}
func (s *Surface) updateLayerFocus() {
	shared := 0
	for shared < len(s.focusLayers) && shared < len(s.layers) && s.focusLayers[shared].id == s.layers[shared] {
		shared++
	}
	for len(s.focusLayers) > shared {
		last := s.focusLayers[len(s.focusLayers)-1]
		s.changeFocus(last.returnTo)
		s.focusLayers = s.focusLayers[:len(s.focusLayers)-1]
	}
	for _, id := range s.layers[shared:] {
		s.focusLayers = append(s.focusLayers, focusLayer{id, s.focus})
		s.changeFocus("")
		e := s.entries[s.index[id]].element
		// Only the top layer is eligible for focus.
		if id == s.modal {
			if !s.Focus(e.autoFocus) {
				s.focusNext(false)
			}
		}
	}
}

func (s *Surface) inScope(item entry) bool {
	if s.modal == "" || item.modal == s.modal {
		return true
	}
	if i, ok := s.index[s.modal]; ok {
		panel := s.entries[i].element
		return panel.allowAnchorFocus && panel.anchor == item.element.id
	}
	return false
}
