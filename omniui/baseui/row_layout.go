package baseui

// Keep measurements in child order, excluding hidden and out-of-flow nodes.
// The common short row fits in the caller's stack buffer.
type rowSize struct {
	index          int
	original, w, h float64
}

// rowSizes assigns growing children their share of remaining width before
// measuring wrapped height. Intrinsic flexible children shrink when necessary;
// explicitly sized children retain their requested width.
func (s *Surface) rowSizes(e *Element, width float64, result []rowSize) int {
	fixed, grow := 0., 0.
	count := 0
	for index, c := range e.children {
		if c.hidden || overlay(c) || isAbsolute(c) || (c.toast != nil && !c.toast.active) {
			continue
		}
		w, h := s.measure(c, width)
		r := rowSize{index: index, original: w, w: w, h: h}
		if c.grow > 0 {
			grow += c.grow
			r.w = 0
		} else {
			fixed += w
		}
		result[count] = r
		count++
	}
	result = result[:count]
	available := max(0, width-float64(max(0, len(result)-1))*e.gap)
	if fixed > available {
		flexible := 0.
		for _, r := range result {
			if e.children[r.index].width == 0 && e.children[r.index].grow == 0 {
				flexible += r.w
			}
		}
		reduction := min(flexible, fixed-available)
		if flexible > 0 {
			for i := range result {
				r := &result[i]
				if e.children[r.index].width == 0 && e.children[r.index].grow == 0 {
					r.w = max(0, r.w-reduction*r.w/flexible)
				}
			}
			fixed -= reduction
		}
	}
	// Freeze constrained children and redistribute their unused share. Merely
	// clipping MaxWidth during placement leaves a hole at the end of the row.
	var local [8]int
	pending := local[:0]
	if grow > 0 {
		for i, r := range result {
			if e.children[r.index].grow > 0 {
				pending = append(pending, i)
			}
		}
	}
	remaining := max(0, available-fixed)
	for len(pending) > 0 {
		violation := 0.
		for _, i := range pending {
			c := e.children[result[i].index]
			w := remaining * c.grow / grow
			clamped := w
			if b := c.boxLayout; b != nil {
				clamped = max(clamped, b.MinWidth)
				if b.MaxWidth > 0 {
					clamped = min(clamped, b.MaxWidth)
				}
			}
			result[i].w = clamped
			violation += clamped - w
		}
		if violation > -1e-8 && violation < 1e-8 {
			break
		}
		weight := grow
		space := remaining
		next := pending[:0]
		for _, i := range pending {
			r := result[i]
			delta := r.w - space*e.children[r.index].grow/weight
			if (violation > 0 && delta > 0) || (violation < 0 && delta < 0) {
				remaining = max(0, remaining-r.w)
				grow -= e.children[r.index].grow
			} else {
				next = append(next, i)
			}
		}
		if len(next) == len(pending) {
			break
		}
		pending = next
	}
	for i := range result {
		r := &result[i]
		if r.w != width {
			_, r.h = s.measure(e.children[r.index], r.w)
		}
	}
	return count
}
