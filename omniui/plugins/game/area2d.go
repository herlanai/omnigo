package game

// Area2D tracks nonblocking overlaps at fixed-step boundaries. Keep one
// instance per trigger. Do not copy it after the first Update.
type Area2D struct {
	Bounds          Box
	Mask            uint32
	inside, scratch map[uint64]bool
	order, next     []uint64
	entered, exited []uint64
}

// Update samples a complete snapshot of bodies with unique stable IDs.
// Entries follow input order and exits follow previous input order. Removal
// and mask changes count as exits. Returned slices last until the next call.
// An object that crosses the entire area between samples is not detected.
func (a *Area2D) Update(bodies []Collider2D) (entered, exited []uint64) {
	if a.inside == nil {
		a.inside = make(map[uint64]bool)
		a.scratch = make(map[uint64]bool)
	}
	clear(a.scratch)
	a.next, a.entered, a.exited = a.next[:0], a.entered[:0], a.exited[:0]
	if validBox(a.Bounds) {
		for _, b := range bodies {
			if b.Layer&a.Mask == 0 || a.scratch[b.ID] || !validBox(b.Bounds) || !a.Bounds.Overlaps(b.Bounds) {
				continue
			}
			a.scratch[b.ID] = true
			a.next = append(a.next, b.ID)
			if !a.inside[b.ID] {
				a.entered = append(a.entered, b.ID)
			}
		}
	}
	for _, id := range a.order {
		if !a.scratch[id] {
			a.exited = append(a.exited, id)
		}
	}
	a.order, a.next = a.next, a.order
	a.inside, a.scratch = a.scratch, a.inside
	return a.entered, a.exited
}

// Contains reports membership at the last Update.
func (a *Area2D) Contains(id uint64) bool { return a.inside[id] }
