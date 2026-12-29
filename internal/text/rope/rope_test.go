package rope

import (
	"math/rand/v2"
	"strings"
	"sync"
	"testing"
	"unicode/utf16"
	"unicode/utf8"
)

func checkTree(t *testing.T, n *node) Summary {
	t.Helper()
	if n == nil {
		return Summary{}
	}
	if len(n.chunk) == 0 || len(n.chunk) > ChunkBytes || !utf8.ValidString(n.chunk) {
		t.Fatal("invalid chunk")
	}
	for _, child := range []*node{n.left, n.right} {
		if child != nil && child.priority > n.priority {
			t.Fatal("heap invariant")
		}
	}
	want := add(add(checkTree(t, n.left), count(n.chunk)), checkTree(t, n.right))
	if n.sum != want {
		t.Fatal("summary mismatch", n.sum, want)
	}
	return want
}
func TestPersistentEditsAgainstString(t *testing.T) {
	rng := rand.New(rand.NewPCG(123, 456))
	want := strings.Repeat("hello 中文 😀\n", 600)
	doc := New(want)
	history := []Text{doc}
	expected := []string{want}
	inserts := []string{"", "Z", "界", "😀\n", "\r\n", "é"}
	for step := 0; step < 1200; step++ {
		r := []rune(want)
		a := rng.IntN(len(r) + 1)
		b := min(len(r), a+rng.IntN(16))
		insert := inserts[rng.IntN(len(inserts))]
		doc = doc.Replace(len(string(r[:a])), len(string(r[:b])), insert)
		want = string(r[:a]) + insert + string(r[b:])
		if doc.String() != want {
			t.Fatalf("edit %d", step)
		}
		if step%31 == 0 {
			checkTree(t, doc.root)
			history = append(history, doc)
			expected = append(expected, want)
		}
	}
	var wg sync.WaitGroup
	for i, version := range history {
		wg.Add(1)
		go func(i int, v Text) {
			defer wg.Done()
			if v.String() != expected[i] {
				t.Error("snapshot changed")
			}
		}(i, version)
	}
	wg.Wait()
}
func TestCoordinatesChunksAndLines(t *testing.T) {
	s := strings.Repeat("a", ChunkBytes-1) + "😀中\r\nsecond\n"
	doc := New(s)
	runes, units := 0, 0
	for at, r := range s {
		if doc.FromRune(runes) != at || doc.UTF16(at) != units || doc.FromUTF16(units) != at || doc.RuneOffset(at) != runes {
			t.Fatal("coordinate", at)
		}
		got, n := doc.RuneAt(at)
		if got != r || n != utf8.RuneLen(r) {
			t.Fatal("RuneAt")
		}
		before, size := doc.RuneBefore(at + n)
		if before != r || size != n {
			t.Fatal("RuneBefore")
		}
		if r > 0xffff {
			if doc.FromUTF16(units+1) != at {
				t.Fatal("surrogate midpoint")
			}
			units++
		}
		units++
		runes++
	}
	if doc.Summary().UTF16 != len(utf16.Encode([]rune(s))) || doc.FromUTF16(99999) != len(s) {
		t.Fatal("end")
	}
	lines := strings.Split(s, "\n")
	start := 0
	doc.EachLine(0, doc.LineCount(), func(i, at int, line string) bool {
		if at != start || line != lines[i] || doc.LineOf(at) != i {
			t.Fatal("line", i)
		}
		start += len(line) + 1
		return true
	})
	last := len(lines) - 1
	doc.EachLineBack(999, 0, func(i, at int, line string) bool {
		if i != last || line != lines[i] {
			t.Fatal("reverse")
		}
		last--
		return true
	})
	calls := 0
	doc.Chunks(0, doc.Len(), func(s string) bool { calls++; return false })
	if calls != 1 {
		t.Fatal("chunk cancellation")
	}
	if !doc.Replace(0, 1, "a").Same(doc) {
		t.Fatal("no-op version")
	}
	if New("😀!").Replace(1, 3, "x").String() != "x😀!" {
		t.Fatal("byte boundary rounding")
	}
}
func FuzzReplace(f *testing.F) {
	f.Add("a😀\nb", 2, 6, "中")
	f.Fuzz(func(t *testing.T, s string, a, b int, insert string) {
		if len(s) > 32000 || len(insert) > 4096 {
			return
		}
		doc := New(s)
		a = doc.boundary(a)
		b = max(a, doc.boundary(b))
		want := doc.Slice(0, a) + strings.ToValidUTF8(insert, "�") + doc.Slice(b, doc.Len())
		got := doc.Replace(a, b, insert)
		if got.String() != want {
			t.Fatal("replace")
		}
		checkTree(t, got.root)
	})
}
func BenchmarkPersistentEdit(b *testing.B) {
	source := New(strings.Repeat("line 😀\n", 100000))
	at := source.FromRune(200000)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		_ = source.Replace(at, at, "x")
	}
}

func TestSliceAcrossChunksClampsBeforeAllocation(t *testing.T) {
	s := strings.Repeat("a", ChunkBytes-1) + "🦋中\n"
	doc := New(s)
	for _, bounds := range [][2]int{{-1, int(^uint(0) >> 1)}, {-5, -2}, {len(s), 0}, {0, 0}, {5, 10}, {ChunkBytes - 3, ChunkBytes + 2}, {ChunkBytes, len(s)}} {
		a, b := bounds[0], bounds[1]
		start := max(0, min(a, len(s)))
		if got, want := doc.Slice(a, b), s[start:max(start, min(b, len(s)))]; got != want {
			t.Fatalf("slice %d,%d: %q want %q", a, b, got, want)
		}
	}
}

func TestBulkSummariesAndLineQueries(t *testing.T) {
	rng := rand.New(rand.NewPCG(117, 888))
	var text strings.Builder
	for i := 0; i < 5000; i++ {
		switch rng.IntN(5) {
		case 0:
			text.WriteString(strings.Repeat("a", rng.IntN(120)))
		case 1:
			text.WriteString("中\r\n🙂a\u0308")
		case 2:
			text.WriteString(strings.Repeat("\n", rng.IntN(15)))
		case 3:
			text.WriteRune(rune(rng.IntN(utf8.MaxRune + 1)))
		case 4:
			text.WriteString("\x80\xff")
		}
	}
	want := strings.ToValidUTF8(text.String(), "�")
	doc, flat := FromString(text.String())
	if flat != want || doc.String() != want {
		t.Fatal("invalid UTF-8 normalization")
	}
	checkTree(t, doc.root)
	var prefix Summary
	for i, r := range want {
		if i < 128 || rng.IntN(33) == 0 {
			if got := doc.prefix(i); got != prefix {
				t.Fatalf("at byte %d, got %+v, want %+v", i, got, prefix)
			}
			if doc.FromRune(prefix.Runes) != i || doc.FromUTF16(prefix.UTF16) != i || doc.LineOf(i) != prefix.Newlines {
				t.Fatal("offset", i)
			}
		}
		prefix.Bytes += utf8.RuneLen(r)
		prefix.Runes++
		prefix.UTF16 += utf16.RuneLen(r)
		if r == '\n' {
			prefix.Newlines++
		}
	}
	if doc.Summary() != prefix {
		t.Fatal("summary", doc.Summary(), prefix)
	}
	lines := strings.Split(want, "\n")
	starts := make([]int, len(lines))
	for i := 1; i < len(lines); i++ {
		starts[i] = starts[i-1] + len(lines[i-1]) + 1
	}
	var wg sync.WaitGroup
	for k := range 8 {
		wg.Go(func() {
			for j := range lines {
				i := (j + k*29) % len(lines)
				if doc.LineStart(i) != starts[i] || doc.Line(i) != lines[i] || doc.LineOf(starts[i]) != i {
					t.Errorf("wrong line %d", i)
					return
				}
				if j%101 == 0 {
					updated := doc.Replace(starts[i], starts[i], "😀")
					if updated.Line(i) != "😀"+lines[i] || doc.Line(i) != lines[i] {
						t.Errorf("stale index at %d", i)
						return
					}
				}
			}
		})
	}
	wg.Wait()
}

func TestLongLineAndDenseNewlineIndex(t *testing.T) {
	for _, s := range []string{strings.Repeat("\n", 65536), strings.Repeat("英🙂", 2400) + "\na\nb", strings.Repeat("界\n", 9000)} {
		doc := New(s)
		lines := strings.Split(s, "\n")
		at := 0
		for i, line := range lines {
			if doc.Line(i) != line || doc.LineStart(i) != at || doc.LineEnd(i) != at+len(line) {
				t.Fatal(i, at)
			}
			at += len(line) + 1
		}
		if doc.Line(-1) != "" || doc.Line(len(lines)) != "" || doc.LineOf(-1) != 0 || doc.LineOf(len(s)+100) != len(lines)-1 {
			t.Fatal("bounds")
		}
	}
}

func TestUnitBlocksIncludeSplitRunes(t *testing.T) {
	const sample = "xé中👩‍💻عא😀1234567"
	for _, prefix := range []int{0, 1, 2, 61, 62, 63, 65, 131} {
		raw := strings.Repeat("a", prefix) + strings.Repeat(sample, 175)
		doc := New(raw)
		for _, edited := range []bool{false, true} {
			if edited {
				doc = doc.Replace(0, 0, "🔥")
				raw = "🔥" + raw
			}
			n, u := 0, 0
			for at, r := range raw {
				for i := range utf8.RuneLen(r) {
					if doc.RuneOffset(at+i) != n || doc.UTF16(at+i) != u {
						t.Fatalf("byte %d counts %d %d", at+i, n, u)
					}
				}
				if doc.FromRune(n) != at || doc.FromUTF16(u) != at || (r > 0xffff && doc.FromUTF16(u+1) != at) {
					t.Fatalf("expected byte %d for rune %d or UTF-16 %d", at, n, u)
				}
				n++
				u += utf16.RuneLen(r)
			}
			if doc.FromRune(n) != len(raw) || doc.FromUTF16(u) != len(raw) {
				t.Fatal("end")
			}
		}
	}
}
