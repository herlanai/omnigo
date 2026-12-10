package baseui

// rowSizes assigns growing children their share of remaining width before
// measuring wrapped height. Intrinsic flexible children shrink when necessary;
// explicitly sized children retain their requested width.
func (s *Surface) rowSizes(e *Element, width float64) map[*Element]Rect {
	result := map[*Element]Rect{}
	fixed, grow := 0., 0.
	count := 0
	for _, c := range e.children {
		if c.hidden || overlay(c) || isAbsolute(c) || (c.toast != nil && !c.toast.active) {
			continue
		}
		w, h := s.measure(c, width)
		if c.grow > 0 {
			grow += c.grow
			w = 0
		} else {
			fixed += w
		}
		result[c] = Rect{W: w, H: h}
		count++
	}
	available := max(0, width-float64(max(0, count-1))*e.gap)
	if fixed > available {
		flexible := 0.
		for _, c := range e.children {
			r, ok := result[c]
			if !ok {
				continue
			}
			if c.width == 0 && c.grow == 0 {
				flexible += r.W
			}
		}
		reduction := min(flexible, fixed-available)
		if flexible > 0 {
			for _, c := range e.children {
				r, ok := result[c]
				if !ok {
					continue
				}
				if c.width == 0 && c.grow == 0 {
					r.W = max(0, r.W-reduction*r.W/flexible)
					result[c] = r
				}
			}
			fixed -= reduction
		}
	}
	// Freeze constrained children and redistribute their unused share. Merely
	// clipping MaxWidth during placement leaves a hole at the end of the row.
	var pending []*Element
	if grow > 0 {
		pending = make([]*Element, 0, count)
	}
	for _, c := range e.children {
		if _, ok := result[c]; ok && c.grow > 0 {
			pending = append(pending, c)
		}
	}
	remaining := max(0, available-fixed)
	for len(pending) > 0 {
		violation := 0.
		for _, c := range pending {
			w := remaining * c.grow / grow
			clamped := w
			if b := c.boxLayout; b != nil {
				clamped = max(clamped, b.MinWidth)
				if b.MaxWidth > 0 {
					clamped = min(clamped, b.MaxWidth)
				}
			}
			r := result[c]
			r.W = clamped
			result[c] = r
			violation += clamped - w
		}
		if violation > -1e-8 && violation < 1e-8 {
			break
		}
		weight := grow
		space := remaining
		next := pending[:0]
		for _, c := range pending {
			delta := result[c].W - space*c.grow/weight
			if (violation > 0 && delta > 0) || (violation < 0 && delta < 0) {
				remaining = max(0, remaining-result[c].W)
				grow -= c.grow
			} else {
				next = append(next, c)
			}
		}
		if len(next) == len(pending) {
			break
		}
		pending = next
	}
	for _, c := range e.children {
		r, ok := result[c]
		if !ok {
			continue
		}
		_, r.H = s.measure(c, r.W)
		result[c] = r
	}
	return result
}
