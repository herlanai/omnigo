// Package rope implements immutable UTF-8 documents using a persistent chunked
// treap. Versions share untouched branches and can be read concurrently.
package rope

import (
	"encoding/binary"
	"math/bits"
	"strings"
	"sync/atomic"
	"unicode/utf8"
)

const ChunkBytes = 2048

type Summary struct{ Bytes, Runes, UTF16, Newlines int }
type node struct {
	left, right *node
	chunk       string
	priority    uint64
	sum         Summary
	// Local counts fit in 16 bits because chunks are at most 2 KiB.
	// Aggregate counts above still use int for the entire document.
	runes, utf16, newlines uint16
	lines                  atomic.Pointer[[]uint16]
	units                  atomic.Pointer[unitIndex]
	// Nonempty only when the whole subtree occupies a single immutable
	// span of the original string. Path copies cannot inherit this field.
	source string
}
type Text struct{ root *node }

var sequence atomic.Uint64

func add(a, b Summary) Summary {
	return Summary{a.Bytes + b.Bytes, a.Runes + b.Runes, a.UTF16 + b.UTF16, a.Newlines + b.Newlines}
}
func count(s string) Summary {
	runes, utf16 := countUnits(s)
	return Summary{Bytes: len(s), Runes: runes, UTF16: utf16, Newlines: strings.Count(s, "\n")}
}

// Count leading bytes, even when an index block cuts through a valid rune.
// Only four-byte leads add a second UTF-16 unit.
func countUnits(s string) (int, int) {
	const high = 0x8080808080808080
	runes := len(s)
	extra := 0
	for len(s) >= 8 {
		w := binary.LittleEndian.Uint64([]byte(s))
		s = s[8:]
		if w&high != 0 {
			runes -= bits.OnesCount64((w &^ (w << 1)) & high)
			extra += bits.OnesCount64(w & (w << 1) & (w << 2) & (w << 3) & high)
		}
	}
	for i := 0; i < len(s); i++ {
		if !utf8.RuneStart(s[i]) {
			runes--
		} else if s[i] >= 0xf0 {
			extra++
		}
	}
	return runes, runes + extra
}
func summary(n *node) Summary {
	if n == nil {
		return Summary{}
	}
	return n.sum
}
func makeNode(l *node, s string, r *node, priority uint64) *node {
	local := count(s)
	n := &node{left: l, right: r, chunk: s, priority: priority,
		runes: uint16(local.Runes), utf16: uint16(local.UTF16), newlines: uint16(local.Newlines)}
	n.sum = add(add(summary(l), local), summary(r))
	return n
}
func (n *node) local() Summary {
	return Summary{len(n.chunk), int(n.runes), int(n.utf16), int(n.newlines)}
}
func (n *node) update() {
	n.sum = add(add(summary(n.left), n.local()), summary(n.right))
}

// The rightmost subtree being sealed during construction ends exactly
// at the current input position. No extra string data is allocated.
func (n *node) seal(prefix string) {
	n.update()
	n.source = prefix[len(prefix)-n.sum.Bytes:]
}
func rebuild(n, l, r *node) *node {
	if l == n.left && r == n.right {
		return n
	}
	next := &node{left: l, right: r, chunk: n.chunk, priority: n.priority,
		runes: n.runes, utf16: n.utf16, newlines: n.newlines}
	if lines := n.lines.Load(); lines != nil {
		next.lines.Store(lines)
	}
	if units := n.units.Load(); units != nil {
		next.units.Store(units)
	}
	next.update()
	return next
}
func leaf(s string) *node {
	if s == "" {
		return nil
	}
	// SplitMix64 distributes monotonically assigned chunk IDs. No shared PRNG state.
	v := sequence.Add(0x9e3779b97f4a7c15)
	v = (v ^ (v >> 30)) * 0xbf58476d1ce4e5b9
	v = (v ^ (v >> 27)) * 0x94d049bb133111eb
	v ^= v >> 31
	return makeNode(nil, s, nil, v)
}
func join(a, b *node) *node {
	if a == nil {
		return b
	}
	if b == nil {
		return a
	}
	if a.priority >= b.priority {
		return rebuild(a, a.left, join(a.right, b))
	}
	return rebuild(b, join(a, b.left), b.right)
}
func split(n *node, at int) (*node, *node) {
	if n == nil {
		return nil, nil
	}
	left := summary(n.left).Bytes
	if at < left {
		a, b := split(n.left, at)
		return a, rebuild(n, b, n.right)
	}
	if at > left+len(n.chunk) {
		a, b := split(n.right, at-left-len(n.chunk))
		return rebuild(n, n.left, a), b
	}
	at -= left
	if at == 0 {
		return n.left, rebuild(n, nil, n.right)
	}
	if at == len(n.chunk) {
		return rebuild(n, n.left, nil), n.right
	}
	return makeNode(n.left, n.chunk[:at], nil, n.priority), makeNode(nil, n.chunk[at:], n.right, n.priority)
}
func New(s string) Text {
	t, _ := FromString(s)
	return t
}

// FromString also returns the normalized source for callers that keep a
// contiguous copy. Validate only once, before building the immutable tree.
func FromString(s string) (Text, string) {
	if !utf8.ValidString(s) {
		s = strings.ToValidUTF8(s, "�")
	}
	if len(s) <= ChunkBytes {
		s = strings.Clone(s)
		return Text{leaf(s)}, s
	}
	source := s
	// Until publication the right spine is private. Pop each node once,
	// after both children are known, instead of persistently joining and
	// copying the spine for every successive chunk.
	var stack [32]*node
	spine := stack[:0]
	for len(s) > 0 {
		end := min(ChunkBytes, len(s))
		if end < len(s) {
			// Keep short lines together and leave room for local typing.
			if i := strings.LastIndexByte(s[end-128:end-16], '\n'); i >= 0 {
				end = end - 128 + i + 1
			}
		}
		for end < len(s) && !utf8.RuneStart(s[end]) {
			end--
		}
		n := leaf(s[:end])
		for len(spine) > 0 && spine[len(spine)-1].priority < n.priority {
			n.left = spine[len(spine)-1]
			n.left.seal(source[:len(source)-len(s)])
			spine = spine[:len(spine)-1]
		}
		if len(spine) > 0 {
			spine[len(spine)-1].right = n
		}
		spine = append(spine, n)
		s = s[end:]
	}
	for i := len(spine) - 1; i >= 0; i-- {
		spine[i].seal(source)
	}
	return Text{spine[0]}, source
}
func (t Text) Summary() Summary { return summary(t.root) }
func (t Text) Len() int         { return summary(t.root).Bytes }
func (t Text) Same(u Text) bool { return t.root == u.root }
func (t Text) ByteAt(at int) byte {
	if at < 0 || at >= t.Len() {
		return 0
	}
	for n := t.root; n != nil; {
		left := summary(n.left).Bytes
		if at < left {
			n = n.left
		} else if at < left+len(n.chunk) {
			return n.chunk[at-left]
		} else {
			at -= left + len(n.chunk)
			n = n.right
		}
	}
	return 0
}
func (t Text) boundary(at int) int {
	at = max(0, min(at, t.Len()))
	if t.Len() == t.Summary().Runes {
		return at
	}
	for at > 0 && at < t.Len() && !utf8.RuneStart(t.ByteAt(at)) {
		at--
	}
	return at
}

// Chunks visits exact byte ranges without flattening the document. Returning false
// stops iteration. Slice/Chunks accept byte offsets; Replace rounds down to UTF-8.
func (t Text) Chunks(start, end int, visit func(string) bool) {
	start = max(0, min(start, t.Len()))
	end = max(start, min(end, t.Len()))
	t.walk(start, end, false, visit)
}

func (t Text) walk(start, end int, combine bool, visit func(string) bool) {
	var walk func(*node, int) bool
	walk = func(n *node, base int) bool {
		if n == nil || base >= end || base+n.sum.Bytes <= start {
			return true
		}
		if combine && n.source != "" {
			return visit(n.source[max(0, start-base):min(len(n.source), end-base)])
		}
		pos := base + summary(n.left).Bytes
		if !walk(n.left, base) {
			return false
		}
		a, b := max(0, start-pos), min(len(n.chunk), end-pos)
		if a < b && !visit(n.chunk[a:b]) {
			return false
		}
		return walk(n.right, pos+len(n.chunk))
	}
	walk(t.root, 0)
}
func (t Text) Slice(start, end int) string {
	start = max(0, min(start, t.Len()))
	end = max(start, min(end, t.Len()))
	if start == end {
		return ""
	}
	// Borrow a single immutable span. A range crossing an edit allocates
	// exactly once, even when exposing the complete document.
	var only string
	var b strings.Builder
	t.walk(start, end, true, func(s string) bool {
		if len(s) == end-start {
			only = s
			return false
		}
		if b.Len() == 0 {
			b.Grow(end - start)
		}
		b.WriteString(s)
		return true
	})
	if only != "" {
		return only
	}
	return b.String()
}
func (t Text) String() string { return t.Slice(0, t.Len()) }
func (t Text) Replace(start, end int, s string) Text {
	start = t.boundary(start)
	end = max(start, t.boundary(end))
	if !utf8.ValidString(s) {
		s = strings.ToValidUTF8(s, "�")
	}
	if root, ok := replaceLocal(t.root, start, end, s); ok {
		if root == t.root {
			return t
		}
		return Text{root}
	}
	if end-start == len(s) && t.Slice(start, end) == s {
		return t
	}
	a, rest := split(t.root, start)
	_, b := split(rest, end-start)
	return Text{join(join(a, New(s).root), b)}
}

// replaceLocal path-copies just the ancestors of one changed chunk. Growing
// past the chunk limit, deleting a whole node and crossing chunks use split.
func replaceLocal(n *node, start, end int, s string) (*node, bool) {
	if n == nil || len(s) > ChunkBytes {
		return nil, false
	}
	left := summary(n.left).Bytes
	if end < left {
		child, ok := replaceLocal(n.left, start, end, s)
		if !ok {
			return nil, false
		}
		return rebuild(n, child, n.right), true
	}
	start, end = start-left, end-left
	if start > len(n.chunk) {
		child, ok := replaceLocal(n.right, start-len(n.chunk), end-len(n.chunk), s)
		if !ok {
			return nil, false
		}
		return rebuild(n, n.left, child), true
	}
	size := len(n.chunk) - (end - start) + len(s)
	if start < 0 || end > len(n.chunk) || size <= 0 || size > ChunkBytes {
		return nil, false
	}
	if n.chunk[start:end] == s {
		return n, true
	}
	chunk := n.chunk[:start] + s + n.chunk[end:]
	return makeNode(n.left, chunk, n.right, n.priority), true
}
func (t Text) prefix(at int) Summary {
	at = t.boundary(at)
	var out Summary
	for n := t.root; n != nil; {
		left := summary(n.left)
		if at < left.Bytes {
			n = n.left
			continue
		}
		out = add(out, left)
		at -= left.Bytes
		if at <= len(n.chunk) {
			return add(out, count(n.chunk[:at]))
		}
		out = add(out, n.local())
		at -= len(n.chunk)
		n = n.right
	}
	return out
}
func (t Text) UTF16(at int) int { return t.unitsAt(at, true) }
func (t Text) LineOf(at int) int {
	if at <= 0 {
		return 0
	}
	if at >= t.Len() {
		return t.Summary().Newlines
	}
	lines := 0
	for n := t.root; n != nil; {
		left := summary(n.left)
		if at < left.Bytes {
			n = n.left
			continue
		}
		at -= left.Bytes
		lines += left.Newlines
		if at <= len(n.chunk) {
			return lines + strings.Count(n.chunk[:at], "\n")
		}
		lines += int(n.newlines)
		at -= len(n.chunk)
		n = n.right
	}
	return lines
}
func (t Text) RuneOffset(at int) int { return t.unitsAt(at, false) }
func (t Text) unitOffset(units int, utf16 bool) int {
	units = max(0, units)
	if t.Len() == t.Summary().Runes {
		return min(units, t.Len())
	}
	pos := 0
	value := func(s Summary) int {
		if utf16 {
			return s.UTF16
		}
		return s.Runes
	}
	for n := t.root; n != nil; {
		left := summary(n.left)
		if units < value(left) {
			n = n.left
			continue
		}
		units -= value(left)
		pos += left.Bytes
		if units >= value(n.local()) {
			units -= value(n.local())
			pos += len(n.chunk)
			n = n.right
			continue
		}
		if int(n.runes) == len(n.chunk) {
			return pos + units
		}
		begin := 0
		if units >= unitBlock && len(n.chunk) >= 2*unitBlock {
			idx := n.unitIndex()
			lo, hi := 0, (len(n.chunk)-1)/unitBlock+1
			for lo+1 < hi {
				mid := (lo + hi) / 2
				if idx[mid].value(utf16) <= units {
					lo = mid
				} else {
					hi = mid
				}
			}
			units -= idx[lo].value(utf16)
			begin = lo * unitBlock
			for begin < len(n.chunk) && !utf8.RuneStart(n.chunk[begin]) {
				begin++
			}
		}
		for at, r := range n.chunk[begin:] {
			size := 1
			if utf16 && r > 0xffff {
				size = 2
			}
			if units < size {
				return pos + begin + at
			}
			units -= size
		}
		pos += len(n.chunk)
		n = n.right
	}
	return pos
}
func (t Text) FromUTF16(units int) int { return t.unitOffset(units, true) }
func (t Text) FromRune(runes int) int  { return t.unitOffset(runes, false) }
func (t Text) RuneAt(at int) (rune, int) {
	if at < 0 || at >= t.Len() {
		return 0, 0
	}
	return utf8.DecodeRuneInString(t.Slice(at, min(t.Len(), at+4)))
}
func (t Text) RuneBefore(at int) (rune, int) {
	if at <= 0 || at > t.Len() {
		return 0, 0
	}
	return utf8.DecodeLastRuneInString(t.Slice(max(0, at-4), at))
}
func (t Text) LineCount() int { return summary(t.root).Newlines + 1 }
func (t Text) LineStart(line int) int {
	pos, _ := t.lineStart(line)
	return pos
}
func (t Text) lineStart(line int) (int, string) {
	if line <= 0 {
		return 0, ""
	}
	if line >= t.LineCount() {
		return t.Len(), ""
	}
	pos := 0
	for n := t.root; n != nil; {
		left := summary(n.left)
		if line <= left.Newlines {
			n = n.left
			continue
		}
		line -= left.Newlines
		pos += left.Bytes
		if line > int(n.newlines) {
			line -= int(n.newlines)
			pos += len(n.chunk)
			n = n.right
			continue
		}
		i := n.afterNewline(line)
		return pos + i, n.chunk[i:]
	}
	return pos, ""
}

// Line offsets fit in uint16 because each chunk is bounded by ChunkBytes.
// Build the index only for chunks queried by a reader, never during open or
// a single-character edit. Concurrent readers can build identical indexes.
func (n *node) afterNewline(line int) int {
	if int(n.newlines) <= 8 {
		i := 0
		for ; line > 0; line-- {
			i += strings.IndexByte(n.chunk[i:], '\n') + 1
		}
		return i
	}
	if offsets := n.lines.Load(); offsets != nil {
		return int((*offsets)[line-1])
	}
	offsets := make([]uint16, int(n.newlines))
	i := 0
	for j := range offsets {
		i += strings.IndexByte(n.chunk[i:], '\n') + 1
		offsets[j] = uint16(i)
	}
	n.lines.Store(&offsets)
	return int(offsets[line-1])
}
func (t Text) LineEnd(line int) int {
	if line < 0 {
		return 0
	}
	if line >= t.LineCount()-1 {
		return t.Len()
	}
	return t.LineStart(line+1) - 1
}
func (t Text) Line(line int) string {
	start, s := t.lineStart(line)
	if at := strings.IndexByte(s, '\n'); at >= 0 {
		return s[:at]
	}
	return t.Slice(start, t.LineEnd(line))
}
func (t Text) EachLine(from, to int, visit func(line, start int, s string) bool) {
	for i := max(0, from); i < min(to, t.LineCount()); i++ {
		if !visit(i, t.LineStart(i), t.Line(i)) {
			return
		}
	}
}
func (t Text) EachLineBack(from, to int, visit func(line, start int, s string) bool) {
	for i := min(from, t.LineCount()-1); i >= max(0, to); i-- {
		if !visit(i, t.LineStart(i), t.Line(i)) {
			return
		}
	}
}
