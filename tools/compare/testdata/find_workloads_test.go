package compare_test

import (
	"fmt"
	"strings"
	"testing"
)

// Compare a changed query with the repeated "next" command separately.
// Both include selecting and reading a match and checking the full count.
func BenchmarkFind(b *testing.B) {
	const n = 10_000
	for _, input := range []struct {
		name, line, first, second string
		fold, word, pattern       bool
		wantFirst, wantSecond     string
	}{
		{"Literal", record, "payload", "index", false, false, false, "payload", "index"},
		{"Unicode", mixed, "你好", "שלום", false, false, false, "你好", "שלום"},
		{"Folded", record, "Payload", "Index", true, false, false, "payload", "index"},
		{"Word", record, "short", "ASCII", false, true, false, "short", "ASCII"},
		{"Regexp", record, "[0-9]{8}", "pay[a-z]+", false, false, true, "12345678", "payload"},
	} {
		text := strings.Repeat(input.line, n)
		for _, mode := range []string{"Change", "Next"} {
			b.Run(input.name+"/"+mode, func(b *testing.B) {
				find := prepareFind(text, input.fold, input.word, input.pattern)
				if count, match := find(input.first); count != n || match != input.wantFirst {
					b.Fatal(count, match)
				}
				query, want := input.first, input.wantFirst
				for b.Loop() {
					if mode == "Change" {
						if query == input.first {
							query, want = input.second, input.wantSecond
						} else {
							query, want = input.first, input.wantFirst
						}
					}
					if count, match := find(query); count != n || match != want {
						b.Fatal(count, match, want)
					}
				}
			})
		}
	}
}

func BenchmarkDiffDistributed(b *testing.B) {
	const n = 12000
	var old, next strings.Builder
	for i := range n {
		line := fmt.Sprintf("line %d\n", i)
		old.WriteString(line)
		if i%4 == 0 {
			next.WriteString("new\n")
		} else {
			next.WriteString(line)
		}
	}
	a, z := old.String(), next.String()
	for b.Loop() {
		hunks := differences(a, z)
		if len(hunks) != n/4 {
			b.Fatalf("got %d hunks, want %d", len(hunks), n/4)
		}
		for i, h := range hunks {
			p := 4 * i
			if h.OldStart != p || h.NewStart != p || h.OldEnd != p+1 || h.NewEnd != p+1 {
				b.Fatal("hunk", i, h)
			}
		}
	}
}
