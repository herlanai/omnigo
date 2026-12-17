package gpu

import (
	"bytes"
	"unsafe"
)

// Glyph alpha masks, premultiplied images, and command words share the
// packed shader buffer. Cache its exact bytes, never source pointers. Merge
// consecutive changed pages into one upload and bound the CPU mirror.
type uploadCache struct {
	capacity int
	mirror   []byte
}

func (c *uploadCache) update(f []fill, allocate func(int), upload func(int, []byte)) {
	const page = 4096
	raw := unsafe.Slice((*byte)(unsafe.Pointer(&f[0])), len(f)*64)
	if c.capacity < len(raw) {
		c.capacity = (len(raw) + page - 1) &^ (page - 1)
		allocate(c.capacity)
		c.mirror = nil
	}
	if len(raw) > 16<<20 {
		c.mirror = nil
		upload(0, raw)
		return
	}
	old := len(c.mirror)
	if cap(c.mirror) < len(raw) {
		c.mirror = make([]byte, len(raw), min(c.capacity, 16<<20))
		old = 0
	} else {
		c.mirror = c.mirror[:len(raw)]
	}
	start := -1
	flush := func(end int) {
		if start < 0 {
			return
		}
		upload(start, raw[start:end])
		copy(c.mirror[start:end], raw[start:end])
		start = -1
	}
	for at := 0; at < len(raw); at += page {
		end := min(at+page, len(raw))
		if end <= old && bytes.Equal(raw[at:end], c.mirror[at:end]) {
			flush(at)
		} else if start < 0 {
			start = at
		}
	}
	flush(len(raw))
}
