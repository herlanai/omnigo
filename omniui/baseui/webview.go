package baseui

// NativeWebView is supplied by an optional platform host on the UI goroutine.
// Place receives logical top-left coordinates and the visible clipping rect.
// The host must hide an empty/noninteractive view and must not retain Painter.
type NativeWebView interface {
	Place(bounds, clip Rect, visible, interactive bool)
	Focus()
}
type WebViewState struct{ view NativeWebView }

func NewWebViewState(view NativeWebView) *WebViewState {
	if view == nil {
		panic("baseui: nil native web view")
	}
	return &WebViewState{view: view}
}

// WebView embeds a real native view. Surface controls placement, clipping,
// focus and hiding on unmount; the creator owns navigation and Close lifetime.
// Platform adapters are optional; the base package has no WebKit/CEF dependency.
func WebView(id string, state *WebViewState) *Element {
	if state == nil || state.view == nil {
		panic("baseui: nil web view state")
	}
	e := Canvas(id, "Web content", func(p *Painter, r Rect) { p.Fill(r, p.theme.Surface, 0) }).Height(280).Role("document")
	e.nativeView = state
	e.onKey = func(ev KeyEvent) bool {
		if ev.Key == "Enter" {
			state.view.Focus()
			return true
		}
		return false
	}
	return e
}

// SyncNativeViews applies the current geometry after layout/scroll. Hosts call
// it before presenting each frame. Hidden controls preserve their loaded page.
func (s *Surface) SyncNativeViews() {
	if len(s.nativeIndices) == 0 && len(s.nativeViews) == 0 {
		return
	}
	next := map[*WebViewState]bool{}
	for _, i := range s.nativeIndices {
		item := s.entries[i]
		v := item.element.nativeView
		next[v] = true
		if host, ok := v.view.(interface {
			PlaceWithOverlays(bounds, clip Rect, interactive bool, holes []Rect)
		}); ok && !s.closed && !item.disabled && !item.element.readOnly && item.clip.W > 0 && item.clip.H > 0 {
			var holes []Rect
			if len(s.layers) > 0 || len(s.hoverCandidates) > 0 || len(s.frameCandidates.notifications) > 0 {
				for _, top := range s.entries[i+1:] {
					if overlay(top.element) {
						if r := intersect(item.clip, top.clip); r.W > 0 && r.H > 0 {
							holes = append(holes, r)
						}
					}
				}
			}
			host.PlaceWithOverlays(item.bounds, item.clip, s.inScope(item), holes)
			continue
		}
		visible := !s.closed && item.clip.W > 0 && item.clip.H > 0 && s.inScope(item)
		v.view.Place(item.bounds, intersect(item.bounds, item.clip), visible, !item.disabled && !item.element.readOnly)
	}
	for view := range s.nativeViews {
		if !next[view] {
			view.view.Place(Rect{}, Rect{}, false, false)
		}
	}
	s.nativeViews = next
}
