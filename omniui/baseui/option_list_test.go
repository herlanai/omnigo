package baseui

import (
	"fmt"
	"strconv"
	"testing"
)

func manyOptions(n int) []Option {
	list := make([]Option, n)
	for i := range list {
		key := strconv.Itoa(i)
		list[i] = Option{ID: key, Label: "Item " + key}
	}
	return list
}

func TestLongSelectWindowAndRemoteFocus(t *testing.T) {
	items := manyOptions(120_000)
	items[1].Disabled = true
	items[9].Disabled = true
	items[60_000].Label = "独有的选项"
	for _, dark := range []bool{false, true} {
		theme := NewTheme(dark)
		theme.MenuStyle = &MenuAppearance{RowHeight: 31, ItemRadius: 7}
		s, err := NewSurface(620, 410, theme)
		if err != nil {
			t.Fatal(err)
		}
		st := &SelectState{Value: "119999"}
		calls := 0
		build := func() { mount(t, s, Select("s", "Pick", st, items, func(string) { calls++ })) }
		build()
		s.Focus("s/trigger")
		s.Key(KeyEvent{Key: "Down"})
		build()
		assert := func(id string) {
			t.Helper()
			item, ok := s.enabled("s/option/" + id)
			if !ok || item.bounds.H != 31 || item.clip.H != 31 || s.Focused() != item.element.id || len(s.entries) > 20 {
				t.Fatalf("wanted %q, focus=%q y=%f bounds=%v clip=%v, entries=%d", id, s.Focused(), st.scroll.Y, item.bounds, item.clip, len(s.entries))
			}
		}
		assert("119999")
		for _, step := range []struct{ key, id string }{{"Down", "0"}, {"Down", "2"}, {"PageDown", "10"}, {"End", "119999"}, {"Home", "0"}} {
			s.Key(KeyEvent{Key: step.key})
			build()
			assert(step.id)
		}
		if err := s.TextInput("独有"); err != nil {
			t.Fatal(err)
		}
		assert("60000")
		if s.Focus("s/option/1") || s.Focus("s/option/invalid") {
			t.Fatal("focused disabled or missing option")
		}
		if _, err := s.Render(); err != nil {
			t.Fatal(err)
		}
		view, _ := s.Bounds("s/scroll")
		if err := s.ScrollTo("s/scroll", 0, 0); err != nil {
			t.Fatal(err)
		}
		if err := s.Wheel(WheelEvent{X: view.X + 15, Y: view.Y + 15, DeltaY: 3300}); err != nil {
			t.Fatal(err)
		}
		if _, ok := s.enabled("s/option/100"); !ok {
			t.Fatal("no row after wheel")
		}
		if s.Focused() != "s/option/60000" {
			t.Fatal("lost keyboard focus")
		}
		click(t, s, "s/option/100")
		build()
		if calls != 1 || st.Open || st.Value != "100" || s.Focused() != "s/trigger" {
			t.Fatalf("pointer selection %d %s %v %s", calls, st.Value, st.Open, s.Focused())
		}
		s.Close()
	}
}

func TestLongComboboxIMEAndMutation(t *testing.T) {
	items := manyOptions(100_000)
	for i := range 200 {
		items[i*500].Label = "候选 " + strconv.Itoa(i)
	}
	items[0].Disabled = true
	s := surface(t)
	st := &ComboboxState{}
	calls := 0
	build := func() { mount(t, s, Combobox("c", "Search", st, items, func(string) { calls++ })) }
	build()
	if len(s.entries) > 3 || !s.Focus("c/input") {
		t.Fatal("closed combobox built options")
	}
	s.SetComposition("候")
	s.Key(KeyEvent{Key: "Enter"})
	if calls != 0 || st.Open {
		t.Fatal("preedit committed")
	}
	if err := s.CommitComposition(); err != nil {
		t.Fatal(err)
	}
	build()
	if s.Focused() != "c/input" || !st.Open || len(s.entries) > 20 {
		t.Fatal("filter", s.Focused(), len(s.entries))
	}
	for range 17 {
		s.Key(KeyEvent{Key: "PageDown"})
		build()
	}
	if st.active != "60000" || st.scroll.Y <= 0 {
		t.Fatal("active", st.active, st.scroll.Y)
	}
	if item, ok := s.enabled("c/option/60000"); !ok || !item.element.selected {
		t.Fatal("active off-screen")
	}
	items[60000].Label = "Updated"
	// A relayout must keep the mounted snapshot until the next build.
	if err := s.ScrollTo("c/scroll", 0, st.scroll.Y); err != nil {
		t.Fatal(err)
	}
	if a, ok := s.AccessibilityByID("c/option/60000"); !ok || a.Label != "候选 120" {
		t.Fatal(a, ok)
	}
	build()
	if _, ok := s.Bounds("c/option/60000"); ok {
		t.Fatal("stale option after mutation")
	}
	s.Key(KeyEvent{Key: "Enter"})
	build()
	if calls != 1 || st.Value != "500" || st.Open || st.Query.String() != "候选 1" {
		t.Fatalf("combo %+v, calls=%d", st, calls)
	}
	st.Query.Set("no match")
	st.Open = true
	build()
	if _, ok := s.Bounds("c/empty"); !ok {
		t.Fatal("missing empty state")
	}
	s.Key(KeyEvent{Key: "Escape"})
	build()
	if st.Open {
		t.Fatal("not dismissed")
	}
}

func TestLongSelectRejectsCollidingHiddenIDs(t *testing.T) {
	s := surface(t)
	st := &SelectState{Open: true}
	view := Select("sel", "Choose", st, manyOptions(1000))
	if err := s.Mount(Column("root", view, Text("sel/option/912", "taken"))); err == nil {
		t.Fatal("virtual duplicate ID accepted")
	}
	if s.Mount(view.ReadOnly(true)) != nil {
		t.Fatal("readonly mount")
	}
	if !s.Focus("sel/option/300") {
		t.Fatal("focus")
	}
	s.Key(KeyEvent{Key: "Enter"})
	if !st.Open || st.Value != "" {
		t.Fatal("inherited read-only ignored")
	}
}

func TestVirtualOptionIDOverlap(t *testing.T) {
	s := surface(t)
	rows := manyOptions(1000)
	rows[850].ID = "b/option/920"
	a := Select("a", "First", &SelectState{Open: true}, rows)
	b := Select("a/option/b", "Second", &SelectState{Open: true}, manyOptions(1000))
	for _, view := range []*Element{Column("root", a, b), Column("root", b, a)} {
		if err := s.Mount(view); err == nil {
			t.Fatal("accepted duplicate off-screen options")
		}
	}

	rows[850].ID = "list/item/60/select"
	list := &VirtualListState{}
	open := &SelectState{Open: true}
	const id = "sel/option/list"
	mount(t, s, Column("root",
		VirtualTextList(id, list, VirtualListOptions{Count: 100, RowHeight: 40, Height: 120, Label: strconv.Itoa}),
		Select("sel", "Choice", open, rows),
	))
	if err := s.ScrollVirtualTextList(id, 60*40); err == nil || list.Scroll.Y != 0 || !open.Open {
		t.Fatalf("conflicting scroll did not roll back: %v scroll=%v open=%v", err, list.Scroll.Y, open.Open)
	}
	if _, ok := s.Bounds(id + "/item/0/select"); !ok {
		t.Fatal("original list disappeared")
	}
	if err := s.ScrollVirtualTextList(id, 30*40); err != nil {
		t.Fatal(err)
	}
}

func TestShrinkingMountReleasesHiddenRows(t *testing.T) {
	s := surface(t)
	mount(t, s, Select("sel", "Choice", &SelectState{Open: true}, manyOptions(1000)))
	previous := s.entries
	mount(t, s, Text("text", "empty"))
	if len(s.entries) != 1 || len(previous) <= 1 {
		t.Fatal("expected a smaller tree")
	}
	for _, item := range previous[1:] {
		if item != (entry{}) {
			t.Fatal("obsolete entry retained after shrinking the tree")
		}
	}
}

func BenchmarkOptionsMount(b *testing.B) {
	for _, n := range []int{1000, 10000, 100000} {
		items := manyOptions(n)
		for _, combo := range []bool{false, true} {
			b.Run(fmt.Sprintf("%d/combo=%t", n, combo), func(b *testing.B) {
				s := surface(b)
				st := &SelectState{Open: true}
				c := &ComboboxState{Open: true, Query: NewTextBuffer("Item")}
				build := func() *Element {
					if combo {
						return Combobox("choice", "Pick", c, items, nil)
					}
					return Select("choice", "Pick", st, items)
				}
				mount(b, s, build())
				for b.Loop() {
					mount(b, s, build())
				}
				b.ReportMetric(float64(len(s.entries)), "mounted/op")
			})
		}
	}
}
