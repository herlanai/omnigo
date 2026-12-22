package baseui

import (
	"bufio"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestEditorParagraphDirection(t *testing.T) {
	b := NewTextBuffer("a א ١")
	face := weightedFace(400, false, 15)
	defer face.Close()
	key := editorLineKey{text: b.String(), size: 15}
	l := b.visualLine(key, face, nil)
	if l.rtl {
		t.Fatal("auto direction")
	}
	b.SetParagraphDirection(RightToLeft)
	r := b.visualLine(key, face, nil)
	if l == r || !r.rtl || r.cells[0].text != "١" || b.String() != key.text {
		t.Fatal("forced RTL", r.display)
	}
	b.SetParagraphDirection(LeftToRight)
	if ltr := b.visualLine(key, face, nil); ltr.rtl || ltr.display != l.display {
		t.Fatal(ltr.display)
	}
	// The Arabic number and the space have the same parity but different
	// levels. Merging them incorrectly reverses punctuation around the number.
	b.SetParagraphDirection(InheritDirection)
	key.text = "+١(٢)"
	if got := b.visualLine(key, face, nil).display; got != "+(٢)١" {
		t.Fatalf("nested numeric order %q", got)
	}
}

// Resolve scalar levels independently of the grapheme-aware rendering tests.
// The files are shipped by the pinned go-text module, not copied into OmniGo.
func TestEditorUnicodeOrder(t *testing.T) {
	dir := os.Getenv("OMNIGO_BIDI_CORPUS")
	if dir == "" {
		t.Skip("set OMNIGO_BIDI_CORPUS to the Unicode bidi test directory")
	}
	samples := map[string]rune{
		"L": 'a', "R": 'א', "AL": 'ا', "EN": '1', "AN": '١', "NSM": '\u0300',
		"LRE": '\u202a', "RLE": '\u202b', "LRO": '\u202d', "RLO": '\u202e', "PDF": '\u202c',
		"LRI": '\u2066', "RLI": '\u2067', "FSI": '\u2068', "PDI": '\u2069',
		"ES": '+', "ET": '%', "CS": ',', "BN": '\u00ad', "B": '\n', "S": '\t', "WS": ' ', "ON": '!',
	}
	for _, name := range []string{"BidiCharacterTest.txt", "BidiTest.txt"} {
		t.Run(name, func(t *testing.T) {
			f, err := os.Open(filepath.Join(dir, name))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			s := bufio.NewScanner(f)
			line, matched, total := 0, 0, 0
			var levels, order []string
			for s.Scan() {
				line++
				payload, _, _ := strings.Cut(s.Text(), "#")
				payload = strings.TrimSpace(payload)
				if payload == "" {
					continue
				}
				if data, ok := strings.CutPrefix(payload, "@Levels:"); ok {
					levels = strings.Fields(data)
					continue
				}
				if data, ok := strings.CutPrefix(payload, "@Reorder:"); ok {
					order = strings.Fields(data)
					continue
				}
				fields := strings.Split(payload, ";")
				var text []rune
				var mask int
				switch len(fields) {
				case 5:
					for _, hex := range strings.Fields(fields[0]) {
						v, err := strconv.ParseUint(hex, 16, 32)
						if err != nil {
							t.Fatal(err)
						}
						text = append(text, rune(v))
					}
					mask = map[string]int{"0": 2, "1": 4, "2": 1}[fields[1]]
					levels, order = strings.Fields(fields[3]), strings.Fields(fields[4])
				case 2:
					for _, class := range strings.Fields(fields[0]) {
						r, ok := samples[class]
						if !ok {
							t.Fatal("unknown class", class)
						}
						text = append(text, r)
					}
					mask, err = strconv.Atoi(strings.TrimSpace(fields[1]))
					if err != nil {
						t.Fatal(err)
					}
				default:
					t.Fatalf("line %d: malformed record", line)
				}
				if len(levels) != len(text) || mask == 0 {
					t.Fatal("invalid record", line)
				}
				for _, direction := range []LayoutDirection{InheritDirection, LeftToRight, RightToLeft} {
					if mask&(1<<direction) == 0 {
						continue
					}
					cells := make([]editorCell, len(text))
					for i := range cells {
						cells[i].start = i
						cells[i].end = i + 1
					}
					rtl := resolveEditorDirection(string(text), cells, direction)
					correct := len(fields) != 5 || rtl == (fields[2] == "1")
					for j, c := range cells {
						if levels[j] != "x" && levels[j] != strconv.Itoa(int(c.level)) {
							correct = false
						}
					}
					reorderEditorCells(cells)
					var got []string
					for _, c := range cells {
						if levels[c.start] != "x" {
							got = append(got, strconv.Itoa(c.start))
						}
					}
					total++
					if correct && slices.Equal(got, order) {
						matched++
					} else if total-matched <= 5 {
						t.Logf("line %d direction %d got %v, want %v levels %v", line, direction, got, order, levels)
					}
				}
			}
			if err = s.Err(); err != nil {
				t.Fatal(err)
			}
			t.Logf("matched %d of %d", matched, total)
			if matched != total || total == 0 {
				t.Fail()
			}
		})
	}
}

func TestEditorWrappedLevelsAndCache(t *testing.T) {
	b := NewTextBuffer("abc ")
	face := weightedFace(400, false, 15)
	defer face.Close()
	key := editorLineKey{text: b.String(), size: 15}
	plain := b.visualLine(key, face, nil)
	key.levels = wrappedLevels(key.text, []byte{1, 1, 1, 1}, false)
	wrapped := b.visualLine(key, face, nil)
	if wrapped.display != "cba " || plain.display != "abc " || wrapped.rtl || wrapped.cells[3].level != 0 {
		t.Fatal("expected a reversed span and LTR trailing whitespace", wrapped.display, plain.display)
	}
	if got := wrappedLevels("abc \u2069", []byte{2, 2, 2, 2, 2}, true); got != "\x01\x02\x02\x02\x01\x01" {
		t.Fatalf("RTL whitespace %v", []byte(got))
	}
}
