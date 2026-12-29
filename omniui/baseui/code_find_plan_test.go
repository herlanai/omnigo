package baseui

import (
	"math/rand/v2"
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"
)

func checkFindAgainstRegexp(t *testing.T, source, pattern string, start, end int, word, fold bool) {
	t.Helper()
	query := pattern
	if fold {
		query = "(?i)" + query
	}
	ref, err := regexp.Compile(query)
	if err != nil {
		return
	}
	st := &CodeEditorState{Text: NewTextBuffer(source), FindOptions: CodeFindOptions{Regexp: true, WholeWord: word, IgnoreCase: fold, Within: &CodeSelection{start, end}}}
	// Search works on the editor's normalized UTF-8 snapshot. Public
	// ranges use runes while the regexp engine returns byte offsets.
	source = st.Text.String()
	snapshot := st.Text.Snapshot()
	start, end = snapshot.FromRune(start), snapshot.FromRune(end)
	index := st.search(pattern)
	if index.err != nil {
		t.Fatal(index.err)
	}
	var want [][2]int
	for _, hit := range ref.FindAllStringIndex(source, -1) {
		a, z := hit[0], hit[1]
		if a < start || z > end || word && !wordEdges(source, a, z) {
			continue
		}
		split := func(p int) bool {
			pos := snapshot.RuneOffset(p)
			return st.Text.snapGrapheme(pos) != pos
		}
		if split(a) || split(z) {
			continue
		}
		want = append(want, [2]int{a, z})
	}
	if len(want) != index.count() {
		t.Fatalf("%q on %q scope %d %d, got %d want %v", query, source, start, end, index.count(), want)
	}
	for i, p := range want {
		a, z := index.bytes(i)
		if a != p[0] || z != p[1] {
			t.Fatalf("%q on %q, got [%d,%d] want %v", query, source, a, z, p)
		}
	}
}

func TestFindPlanMatchesRegexp(t *testing.T) {
	random := rand.New(rand.NewPCG(25, 99))
	patterns := []string{"a", "[0-9]{8}", "x[a-z]+", "a.*", "a.{0,3}", "(?s)a.*", "x[^c]*", "ab?", "[ab]{1,2}", "ab+c", "[bc]x", "[a-c][0-9]", "a|b", "c|d|dx", "a.{3}?", "(x)[0-9]+", "x\\b", "^abc$", "(?m)^abc", "\\d+", "\\pL+", "[x]{2,3}", "\\w+", "[^a-c]+", "(?:ab)+", "X[a-z]*?", "x\\s+", "x\\s?", "x[a-z]{0}", "[\\x00-\\x40]{1,6}", "(?i)[A-K]", "a\\r", "\\r\\n", "\\n", ".", "[^x]*", "x{0,2}"}
	const alphabet = "abcdeXXxA 12_90\r\n\t"
	for range 120 {
		s := make([]byte, random.IntN(120))
		for j := range s {
			s[j] = alphabet[random.IntN(len(alphabet))]
		}
		from, to := random.IntN(len(s)+1), random.IntN(len(s)+1)
		for _, pattern := range patterns {
			checkFindAgainstRegexp(t, string(s), pattern, min(from, to), max(from, to), random.IntN(2) == 0, random.IntN(2) == 0)
		}
	}
	st := &CodeEditorState{Text: NewTextBuffer("x1 x13 x8"), FindOptions: CodeFindOptions{Regexp: true}}
	if n, err := st.ReplaceAll("x[0-9]+", "<$0>$$"); err != nil || n != 3 || st.Text.String() != "<x1>$ <x13>$ <x8>$" {
		t.Fatal(n, err, st.Text.String())
	}
}

func TestPublishedFindIndexAndUnicodeBoundaries(t *testing.T) {
	st := &CodeEditorState{Text: NewTextBuffer("aa bb aa"), Find: FindBarState{Open: true, Query: NewTextBuffer("aa")}}
	var opts CodeEditorOptions
	st.findControls("search", &opts)
	prior := opts.find
	st.FindNext("bb", false)
	if prior.count() != 2 || prior.selection(1) != (CodeSelection{6, 8}) || prior.key.query != "aa" {
		t.Fatal("mutated a mounted index")
	}
	for _, fragment := range []string{"好", "שלום", "👩‍💻", "\u0301", "\u0600", "🇺🇸", "\u200d", "\u0e33", "\r", "\n", "\r\n", "é", "\uff9e"} {
		text := "a" + fragment + "b"
		st.Text = NewTextBuffer(text)
		left, right := 1, 1+utf8.RuneCountInString(fragment)
		want := 0
		if st.Text.snapGrapheme(left) == left && st.Text.snapGrapheme(right) == right {
			want = 1
		}
		if got, err := st.FindMatchCount(fragment); got != want || err != nil {
			t.Fatal(fragment, got, want, err)
		}
	}
	// Unicode case folding can change byte length. The fast ASCII scan
	// must never be used for either side of such a comparison.
	st.Text = NewTextBuffer("K K k")
	st.FindOptions = CodeFindOptions{IgnoreCase: true}
	if n, err := st.ReplaceAll("k", "y"); err != nil || n != 3 || st.Text.String() != "y y y" {
		t.Fatal(n, err, st.Text.String())
	}
}

func FuzzFindASCIIPlan(f *testing.F) {
	f.Add("x[a-z]+", "xx xabc xyz")
	f.Add("[a-z0-9]{2,4}", "ab12\r\nC")
	f.Add("0", "\x800")
	f.Add("[a-z]+", "é\r\nb你好")
	f.Fuzz(func(t *testing.T, pattern, source string) {
		if len(pattern) > 100 || len(source) > 512 || len(pattern) == 0 || !utf8.ValidString(pattern) {
			t.Skip()
		}
		checkFindAgainstRegexp(t, source, pattern, 0, utf8.RuneCountInString(strings.ToValidUTF8(source, "�")), false, false)
	})
}
