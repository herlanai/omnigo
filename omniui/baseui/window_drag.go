package baseui

// CanStartWindowDrag permits native window dragging only on blank parts of a
// mounted region. Controls keep their input even when nested inside a draggable
// toolbar. Open modal/popover surfaces must handle dismissal before window drag.
func (s *Surface) CanStartWindowDrag(region string, x, y float64) bool {
	if s.closed || !finite(x) || !finite(y) || s.modal != "" {
		return false
	}
	i, ok := s.index[region]
	if !ok || !s.entries[i].clip.Contains(x, y) {
		return false
	}
	for _, entry := range s.entries {
		e := entry.element
		if overlay(e) && entry.clip.W > 0 && entry.clip.H > 0 && (e.hoverOptions == nil || !e.hoverOptions.tooltip) {
			return false
		}
		if entry.clip.Contains(x, y) && interactive(e) {
			return false
		}
	}
	return true
}
