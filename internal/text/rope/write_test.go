package rope

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
)

type byteSink struct{ io.Writer }
type limitedSink struct {
	remaining, calls int
	err              error
}

func (w *limitedSink) Write(b []byte) (int, error)       { return w.accept(len(b)) }
func (w *limitedSink) WriteString(s string) (int, error) { return w.accept(len(s)) }
func (w *limitedSink) accept(size int) (int, error) {
	w.calls++
	if size <= w.remaining {
		w.remaining -= size
		return size, nil
	}
	n := w.remaining
	w.remaining = 0
	return n, w.err
}

func TestWriteToRetainsTextAndSnapshotOwnership(t *testing.T) {
	text := strings.Repeat("a😀\nβ\r\nname\rvalue\x00", 6000)
	fresh := New(text)
	edit := fresh.Replace(0, 1, "after")
	for _, tc := range []struct {
		doc  Text
		want string
	}{{Text{}, ""}, {New("小"), "小"}, {fresh, text}, {edit, "after" + text[1:]}, {fresh.Replace(0, 1, "a"), text}, {edit.Replace(0, edit.Len(), ""), ""}} {
		for _, byBytes := range []bool{false, true} {
			var data bytes.Buffer
			var writer io.Writer = &data
			if byBytes {
				writer = byteSink{writer}
			}
			count, err := tc.doc.WriteTo(writer)
			if err != nil || count != int64(len(tc.want)) || data.String() != tc.want || tc.doc.String() != tc.want || tc.doc.Slice(-1, len(tc.want)+50) != tc.want {
				t.Fatalf("bytes=%v len=%d wrote %d, %v", byBytes, len(tc.want), count, err)
			}
		}
	}
	if fresh.root.source != text || edit.root.source != "" || !fresh.Replace(0, 1, "a").Same(fresh) {
		t.Fatal("stale or duplicated source")
	}
	if got := fresh.Slice(2037, 8000); got != text[2037:8000] {
		t.Fatal("spanning slice")
	}
}
func TestWriteToStopsOnFirstFailure(t *testing.T) {
	for _, text := range []Text{New(strings.Repeat("x", 84000)), New(strings.Repeat("x", 84000)).Replace(50, 80, "y")} {
		for _, byBytes := range []bool{false, true} {
			for _, cause := range []error{nil, errors.New("full")} {
				out := &limitedSink{remaining: 47000, err: cause}
				var w io.Writer = out
				if byBytes {
					w = byteSink{w}
				}
				n, err := text.WriteTo(w)
				want := cause
				if want == nil {
					want = io.ErrShortWrite
				}
				if n != 47000 || !errors.Is(err, want) || out.calls > 28 || byBytes && out.calls != 2 {
					t.Fatalf("bytes=%v n=%d calls=%d err=%v", byBytes, n, out.calls, err)
				}
			}
		}
	}
}

func TestSpansRetainOriginalChunksAfterEdits(t *testing.T) {
	source := strings.Repeat("小\n"+strings.Repeat("x", 1976)+"😀文\r\n", 180)
	initial := New(source)
	doc := initial
	want := source
	for i := range 120 {
		at := doc.boundary(i * 19973 % len(want))
		end := doc.boundary(min(len(want), at+(i*193%4580)))
		insert := strings.Repeat("界", i*7%840)
		want = want[:at] + insert + want[end:]
		doc = doc.Replace(at, end, insert)
		var all strings.Builder
		doc.Chunks(0, doc.Len(), func(c string) bool {
			if len(c) == 0 || len(c) > ChunkBytes {
				t.Fatal("public chunk", len(c))
			}
			all.WriteString(c)
			return true
		})
		if all.String() != want || doc.String() != want || initial.String() != source {
			t.Fatal("span mismatch", i)
		}
		for j := range 12 {
			a := (i*7919 + j*1267) % len(want)
			b := min(a+15+j*3183, len(want))
			if doc.Slice(a, b) != want[a:b] {
				t.Fatal("slice mismatch", i, a, b)
			}
		}
	}
}
