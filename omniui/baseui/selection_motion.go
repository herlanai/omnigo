package baseui

import "time"

const selectionDuration = 160 * time.Millisecond

type selectionMotion struct {
	start       time.Duration
	from, to    float64
	kind        Kind
	fadingMixed bool
}

func checkedValue(e *Element) float64 {
	if e.checked || e.mixed {
		return 1
	}
	return 0
}

func (s *Surface) selectionPosition(e *Element) float64 {
	m, ok := s.selections[e.id]
	if !ok {
		return checkedValue(e)
	}
	u := min(1., float64(s.now-m.start)/float64(selectionDuration))
	return m.from + (m.to-m.from)*u*u*(3-2*u)
}

// Compare against the last mounted snapshot. Reversals start at the current
// visual position while accessibility and input always use the new value.
func (s *Surface) selectionChange(e *Element) (selectionMotion, bool) {
	if s.inactive || s.theme.ReduceMotion || (e.kind != SwitchKind && e.kind != RadioKind && e.kind != CheckboxKind) {
		return selectionMotion{}, false
	}
	old, ok := s.enabled(e.id)
	if !ok || old.element.kind != e.kind || old.element.readOnly || checkedValue(old.element) == checkedValue(e) {
		return selectionMotion{}, false
	}
	return selectionMotion{start: s.now, from: s.selectionPosition(old.element), to: checkedValue(e), kind: e.kind, fadingMixed: old.element.mixed && !e.checked}, true
}

func (s *Surface) pruneSelections() {
	for id, m := range s.selections {
		item, ok := s.enabled(id)
		if !ok || item.element.kind != m.kind || item.element.readOnly || s.now-m.start >= selectionDuration || m.from == m.to {
			delete(s.selections, id)
		}
	}
}
