package gpu

import (
	"bytes"
	"math"
	"testing"
	"unsafe"
)

func TestUploadCache(t *testing.T) {
	var cache uploadCache
	var buffer []byte
	fills := make([]fill, 200)
	check := func(f []fill, calls, written int) {
		t.Helper()
		count, total := 0, 0
		cache.update(f, func(n int) { buffer = make([]byte, n) }, func(at int, b []byte) { count++; total += len(b); copy(buffer[at:], b) })
		raw := unsafe.Slice((*byte)(unsafe.Pointer(&f[0])), len(f)*64)
		if count != calls || total != written || !bytes.Equal(raw, buffer[:len(raw)]) {
			t.Fatalf("uploads=%d bytes=%d, want %d %d", count, total, calls, written)
		}
	}
	check(fills, 1, len(fills)*64)
	check(fills, 0, 0)
	fills[70].Bounds[1] = math.Float32frombits(0x7fffffff)
	fills[159].Bounds[0] = 1
	check(fills, 1, 8192)
	check(fills, 0, 0)
	fills[70].Bounds[1] = math.Float32frombits(0x7ffffffe)
	fills[199].Color[2] = 1
	check(fills, 2, 4096+512)
	check(fills[:64], 0, 0)
	check(fills, 1, len(fills)*64-4096)
	cache = uploadCache{}
	check(fills, 1, len(fills)*64)
}
