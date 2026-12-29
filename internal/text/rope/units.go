package rope

import "unicode/utf8"

// Short ASCII chunks never allocate an index. Each populated mixed chunk
// stores its prefix counts in 128 bytes, shared by subsequent path copies.
const unitBlock = 64

type unitMark struct{ runes, utf16 uint16 }
type unitIndex [ChunkBytes / unitBlock]unitMark

func (m unitMark) value(utf16 bool) int {
	if utf16 {
		return int(m.utf16)
	}
	return int(m.runes)
}

func (n *node) unitIndex() *unitIndex {
	if ready := n.units.Load(); ready != nil {
		return ready
	}
	idx := new(unitIndex)
	r, u := 0, 0
	for at := unitBlock; at < len(n.chunk); at += unitBlock {
		a, b := countUnits(n.chunk[at-unitBlock : at])
		r += a
		u += b
		idx[at/unitBlock] = unitMark{uint16(r), uint16(u)}
	}
	if !n.units.CompareAndSwap(nil, idx) {
		return n.units.Load()
	}
	return idx
}

func (t Text) unitsAt(at int, utf16 bool) int {
	if at <= 0 {
		return 0
	}
	metric := func(s Summary) int {
		if utf16 {
			return s.UTF16
		}
		return s.Runes
	}
	if at >= t.Len() {
		return metric(t.Summary())
	}
	if t.Len() == t.Summary().Runes {
		return at
	}
	units := 0
	for n := t.root; n != nil; {
		left := summary(n.left)
		if at < left.Bytes {
			n = n.left
			continue
		}
		at -= left.Bytes
		units += metric(left)
		if at >= len(n.chunk) {
			units += metric(n.local())
			at -= len(n.chunk)
			if at == 0 {
				return units
			}
			n = n.right
			continue
		}
		if int(n.runes) == len(n.chunk) {
			return units + at
		}
		for at > 0 && !utf8.RuneStart(n.chunk[at]) {
			at--
		}
		start := 0
		if at >= unitBlock && len(n.chunk) >= 2*unitBlock {
			start = at / unitBlock * unitBlock
			units += n.unitIndex()[at/unitBlock].value(utf16)
		}
		r, u := countUnits(n.chunk[start:at])
		if utf16 {
			return units + u
		}
		return units + r
	}
	return units
}
