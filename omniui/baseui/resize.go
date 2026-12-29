package baseui

import "errors"

// Resize relayouts the mounted tree while preserving control state and focus.
// Like Mount it must be called on the owning UI goroutine.
func (s *Surface) Resize(width, height int) error {
	if s.closed {
		return errors.New("baseui: surface closed")
	}
	if width <= 0 || height <= 0 || width > 16384 || height > 16384 || int64(width)*int64(height) > 64_000_000 {
		return errors.New("baseui: invalid surface dimensions")
	}
	if s.width == width && s.height == height {
		return nil
	}
	oldWidth, oldHeight := s.width, s.height
	s.width, s.height = width, height
	if s.root != nil {
		var err error
		if canResizeSnapshot(s.root) {
			// An immutable retained snapshot needs geometry and interaction
			// reconciliation only. Keep external state validation on Mount.
			err = s.commitMount(s.root, nil, nil, nil)
		} else {
			err = s.Mount(s.root)
		}
		if err != nil {
			s.width, s.height = oldWidth, oldHeight
			return err
		}
	}
	return nil
}

func canResizeSnapshot(e *Element) bool {
	if e.bindings != nil || e.buffer != nil || e.split != nil || e.nativeSelect != nil ||
		e.hoverOptions != nil || e.animateSurface || e.notifications != nil || e.toast != nil ||
		e.scroll != nil && (!finite(e.scroll.X) || !finite(e.scroll.Y)) {
		return false
	}
	for _, c := range e.children {
		if !canResizeSnapshot(c) {
			return false
		}
	}
	return true
}
