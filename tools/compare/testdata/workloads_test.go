// Compile this file with just one adapter in the module under test.
// All inputs, assertions and timed sections are shared by both builds.
package compare_test

import (
	"bytes"
	"fmt"
	"io"
	"strings"
	"testing"
	"testing/fstest"
)

// Sample a sliding 32 KiB window from a snapshot. Both APIs return an
// immutable string. They can share storage if the source is contiguous.
func BenchmarkSlice(b *testing.B) {
	const window = 32 << 10
	for _, dirty := range []bool{false, true} {
		name := "Initial"
		if dirty {
			name = "Edited"
		}
		b.Run(name, func(b *testing.B) {
			source := strings.Repeat(record, rows)
			buf := newBuffer(source)
			if dirty {
				at := len(source) / 2
				prepareEdit(buf, []edit{{Start: at, End: at + 1, Text: "!"}})()
				source = source[:at] + "!" + source[at+1:]
			}
			doc := buf.Snapshot()
			// Verify whole windows before the clock. Inside the loop inspect
			// the same three positions even when one result shares storage.
			for _, pos := range []int{0, len(source)/2 - window/2, len(source) - window} {
				if doc.Slice(pos, pos+window) != source[pos:pos+window] {
					b.Fatal("window content")
				}
			}
			i := 0
			for b.Loop() {
				i = (i + 7919) % (len(source) - window)
				chunk := doc.Slice(i, i+window)
				if len(chunk) != window || chunk[0] != source[i] ||
					chunk[window/2] != source[i+window/2] || chunk[window-1] != source[i+window-1] {
					b.Fatal("window")
				}
			}
		})
	}
}

// Save into a reused application buffer. The older baseline only exposes
// String. Compare every byte after the timed section, including CRLF.
func BenchmarkSave(b *testing.B) {
	for _, name := range []string{"Original", "Edited", "MixedEOL"} {
		b.Run(name, func(b *testing.B) {
			source := strings.Repeat(record, rows)
			if name == "MixedEOL" {
				source = strings.Repeat(mixed+strings.TrimSuffix(record, "\n")+"\r\n", rows/2)
			}
			buf := newBuffer(source)
			if name == "Edited" {
				at := len(source) / 2
				prepareEdit(buf, []edit{{Start: at, End: at + 1, Text: "!"}})()
				source = source[:at] + "!" + source[at+1:]
			}
			doc := buf.Snapshot()
			var dst bytes.Buffer
			dst.Grow(len(source))
			writer, ok := any(doc).(io.WriterTo)
			b.SetBytes(int64(len(source)))
			for b.Loop() {
				dst.Reset()
				if ok {
					if n, err := writer.WriteTo(&dst); err != nil || n != int64(len(source)) {
						b.Fatal(n, err)
					}
				} else {
					dst.WriteString(doc.String())
				}
			}
			if !bytes.Equal(dst.Bytes(), []byte(source)) {
				b.Fatal("saved bytes differ")
			}
		})
	}
}

const rows = 100_000
const record = "index = 12345678; payload = short ASCII text\n"
const mixed = "index = 12345678; payload = 你好 👩‍💻 و שלום\n"

func BenchmarkOpen(b *testing.B) {
	for _, line := range []string{record, mixed} {
		source := strings.Repeat(line, rows)
		name := "ASCII"
		if line == mixed {
			name = "Mixed"
		}
		b.Run(name, func(b *testing.B) {
			b.SetBytes(int64(len(source)))
			var snapshot document
			for b.Loop() {
				snapshot = newBuffer(source).Snapshot()
			}
			if snapshot.LineCount() != rows+1 || snapshot.String() != source {
				b.Fatal("open changed content")
			}
		})
	}
}

func BenchmarkLines(b *testing.B) {
	for _, line := range []string{record, mixed} {
		doc := newBuffer(strings.Repeat(line, rows)).Snapshot()
		name := "ASCII"
		if line == mixed {
			name = "Mixed"
		}
		b.Run(name, func(b *testing.B) {
			i := 0
			for b.Loop() {
				i = (i + 7919) % rows
				start := doc.LineStart(i)
				if start != i*len(line) || doc.LineOf(start+8) != i || doc.Line(i) != line[:len(line)-1] {
					b.Fatal("incorrect position or line")
				}
			}
		})
	}
}

// ASCII makes byte and rune offsets coincide. Each iteration includes an
// undo, keeping the document and the depth of the undo stack stationary.
func BenchmarkEditUndo(b *testing.B) {
	source := strings.Repeat(record, rows)
	for _, n := range []int{1, 64, 4096} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			buf := newBuffer(source)
			edits := make([]edit, n)
			for i := range edits {
				start := ((2*i+1)*rows/(2*n))*len(record) + 8
				edits[i] = edit{Start: start, End: start + 8, Text: "000000000"}
			}
			replace := prepareEdit(buf, edits)
			replace()
			var want strings.Builder
			last := 0
			for _, e := range edits {
				want.WriteString(source[last:e.Start])
				want.WriteString(e.Text)
				last = e.End
			}
			want.WriteString(source[last:])
			if buf.String() != want.String() {
				b.Fatal("batch")
			}
			if !buf.Undo() || buf.String() != source {
				b.Fatal("undo")
			}
			for b.Loop() {
				replace()
				if !buf.Undo() {
					b.Fatal("no edit")
				}
			}
			if buf.String() != source {
				b.Fatal("undo changed content")
			}
		})
	}
}

func BenchmarkDiff(b *testing.B) {
	var old, next strings.Builder
	for i := range 10000 {
		fmt.Fprintf(&old, "unchanged %d\n", i)
		if i%1000 == 500 {
			fmt.Fprintf(&next, "changed %d\n", i)
		} else {
			fmt.Fprintf(&next, "unchanged %d\n", i)
		}
	}
	a, z := old.String(), next.String()
	for b.Loop() {
		hunks := differences(a, z)
		if len(hunks) != 10 {
			b.Fatal("hunks", len(hunks))
		}
		for i, h := range hunks {
			p := i*1000 + 500
			if h.OldStart != p || h.NewStart != p || h.OldEnd != p+1 || h.NewEnd != p+1 {
				b.Fatal("hunk", i, h)
			}
		}
	}
}

func BenchmarkDerived(b *testing.B) {
	set, get := counter()
	if get() != 0 {
		b.Fatal("initial value")
	}
	i := 0
	for b.Loop() {
		i++
		set(i)
		if get() != i*2 {
			b.Fatal("stale value")
		}
	}
}

func BenchmarkMessages(b *testing.B) {
	files := fstest.MapFS{
		"en.json": {Data: []byte(`{"fixed":"Saved","hello":"Hello, {name}!","items":"{count, plural, one {# file} other {# files}}"}`)},
		"de.json": {Data: []byte(`{"fixed":"Gespeichert","hello":"Hallo, {name}!"}`)},
	}
	format := catalog(files)
	args := map[string]any{"count": 42, "name": "世界"}
	for _, c := range []struct{ lang, id, want string }{
		{"en", "fixed", "Saved"}, {"de", "hello", "Hallo, 世界!"}, {"en", "items", "42 files"}, {"de-DE", "hello", "Hallo, 世界!"}, {"de", "items", "42 files"},
	} {
		b.Run(c.lang+"/"+c.id, func(b *testing.B) {
			for b.Loop() {
				if got := format(c.lang, c.id, args); got != c.want {
					b.Fatalf("%q, want %q", got, c.want)
				}
			}
		})
	}
}
