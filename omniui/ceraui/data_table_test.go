package ceraui

import (
	"slices"
	"strconv"
	"testing"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

func tableFixture(n int) ([]DataColumn, []map[string]string) {
	cols := []DataColumn{{Key: "id", Label: "ID", Numeric: true}, {Key: "region", Label: "Region"}, {Key: "qty", Label: "Qty"}, {Key: "price", Label: "Price"}, {Key: "amount", Label: "Amount"}}
	rows := make([]map[string]string, n)
	for i := range rows {
		rows[i] = map[string]string{"id": strconv.Itoa(i), "region": "北京", "qty": "5", "price": "6", "amount": "30"}
	}
	return cols, rows
}

func TestDataTableWindowAndStickyHeader(t *testing.T) {
	theme := Theme{}
	s := dataTest(t, theme)
	cols, data := tableFixture(100000)
	var changed []DataSort
	state := &DataTableState{Revision: 1, OnSortChange: func(sort DataSort) { changed = append(changed, sort) }}
	mount := func() {
		t.Helper()
		s.check(s.Mount(theme.DataTable("table", "Inventory", state, cols, data)))
		if n := len(s.Accessibility()); n > 130 {
			t.Fatalf("too many mounted controls: %d", n)
		}
	}
	value := func(id, expected string) {
		t.Helper()
		v, ok := s.AccessibilityByID("table/row/" + id + "/0/value")
		if !ok || v.Value != expected {
			t.Fatalf("row %s value %q, want %q", id, v.Value, expected)
		}
	}
	absent := func(id string) {
		t.Helper()
		if _, ok := s.Bounds("table/row/" + id); ok {
			t.Fatalf("unexpected row %s", id)
		}
	}

	mount()
	header := s.box("table/head")
	_, limit := state.Scroll.Limits()
	if limit != 100000*39+46-220 {
		t.Fatalf("scroll limit %g", limit)
	}
	value("0", "0")
	absent("7")
	s.check(s.Wheel(ui.WheelEvent{X: 150, Y: 125, DeltaY: 50000*39 + 20}))
	mount()
	if b := s.box("table/row/50000"); b.Y != header.Y+header.H-20 {
		t.Fatalf("partially visible row at %v", b)
	}
	value("49998", "49998")
	value("50006", "50006")
	absent("49997")
	absent("50007")
	absent("0")
	if !s.Focus("table") {
		t.Fatal("table did not accept focus")
	}
	s.key("End")
	mount()
	if b := s.box("table/row/99999"); b.Y+b.H != 220 || state.Scroll.Y != limit || s.box("table/head") != header {
		t.Fatalf("invalid end geometry %v at %g", b, state.Scroll.Y)
	}
	value("99999", "99999")
	s.click("table/head/0")
	mount()
	value("99999", "99999")
	if h, ok := s.AccessibilityByID("table/head/0"); !ok || !h.Focused || h.Description != "ascending" {
		t.Fatalf("ascending header lost focus or direction: %+v", h)
	}
	s.key("Enter")
	mount()
	value("99999", "0")
	if h, ok := s.AccessibilityByID("table/head/0"); !ok || !h.Focused || h.Description != "descending" {
		t.Fatalf("descending header lost focus or direction: %+v", h)
	}
	for i := range cols {
		head := s.box("table/head/" + strconv.Itoa(i))
		cell := s.box("table/row/99999/" + strconv.Itoa(i))
		if head.X != cell.X || head.W != cell.W {
			t.Fatalf("header %v misaligned with cell %v", head, cell)
		}
	}
	if !slices.Equal(changed, []DataSort{{Key: "id"}, {Key: "id", Descending: true}}) || data[0]["id"] != "0" {
		t.Fatalf("unexpected sort callback or source mutation: %v", changed)
	}
	if state.Scroll.Y != limit || s.box("table/head") != header {
		t.Fatal("sort moved scroll position or header")
	}
	data = data[:3]
	state.Revision++
	mount()
	value("0", "2")
	if state.Scroll.Y != 0 || s.box("table").H != 46+3*39 {
		t.Fatal("did not clamp scroll after shrinking the dataset")
	}
	data = nil
	mount()
	absent("0")
	if state.order != nil || s.box("table").H != 46 {
		t.Fatal("empty table retained sort index or extra height")
	}
}

func TestDataTableResizesAtEnd(t *testing.T) {
	theme := Theme{}
	s := dataTest(t, theme)
	cols, data := tableFixture(1000)
	state := &DataTableState{}
	for _, height := range []float64{124, 436, 220} {
		state.MaxHeight = height
		state.Scroll.Y = 39000
		s.check(s.Mount(theme.DataTable("table", "Inventory", state, cols, data)))
		if bottom := s.box("table/row/999"); bottom.Y+bottom.H != height {
			t.Fatalf("last row %v at height %g", bottom, height)
		}
		top := "table/row/" + strconv.Itoa(1000-int((height-46)/39)-1)
		if b := s.box(top); b.Y > 46 {
			t.Fatalf("gap below header at height %g: %v", height, b)
		}
	}
}

func TestDataTableSortInvalidation(t *testing.T) {
	theme := Theme{Dark: true}
	s := dataTest(t, theme)
	cols := []DataColumn{{Key: "n", Label: "Number", Numeric: true}, {Key: "name", Label: "Name"}}
	data := []map[string]string{{"n": "x", "name": "a"}, {"n": "2", "name": "b"}, {"n": "11", "name": "c"}}
	state := &DataTableState{Sort: DataSort{Key: "n"}}
	check := func(want ...string) {
		t.Helper()
		s.mount(theme.DataTable("table", "Stats", state, cols, data))
		for i, expected := range want {
			entry, ok := s.AccessibilityByID("table/row/" + strconv.Itoa(i) + "/1/value")
			if !ok || entry.Value != expected {
				t.Fatalf("row %d: got %q, want %q", i, entry.Value, expected)
			}
		}
	}
	check("b", "c", "a")
	cached := state.order
	data[1]["name"] = "b2"
	check("b2", "c", "a")
	if state.order != cached {
		t.Fatal("rebuilt sort order for unrelated cell update")
	}
	data[0]["n"] = "-3"
	check("a", "b2", "c")
	data[0], data[2] = data[2], data[0]
	check("a", "b2", "c")
	data[1] = map[string]string{"n": "-10", "name": "d"}
	check("d", "a", "c")
	cols[0].Numeric = false
	check("a", "d", "c")
	state.Revision = 1
	state.Sort = DataSort{Key: "name"}
	check("a", "c", "d")
	cached = state.order
	check("a", "c", "d")
	if cached != state.order || len(cached.keys) != 0 {
		t.Fatal("did not reuse compact revision-based order")
	}
	data[0]["name"] = "z"
	state.Revision++
	check("a", "d", "z")
	data[2]["name"] = "ä"
	state.Revision++
	state.Locale = "de"
	check("ä", "d", "z")
	state.Locale = "sv"
	check("d", "z", "ä")
	cols[1].NoSort = true
	check("z", "d", "ä")
	if state.order != nil {
		t.Fatal("disabled sorting retained index")
	}
}

func BenchmarkDataTableMount(b *testing.B) {
	for _, tc := range []struct {
		name     string
		n        int
		sort     DataSort
		revision uint64
	}{
		{"50", 50, DataSort{}, 0},
		{"1000", 1000, DataSort{}, 0},
		{"100000", 100000, DataSort{}, 0},
		{"100000-sorted", 100000, DataSort{Key: "id", Descending: true}, 0},
		{"100000-revision", 100000, DataSort{Key: "id", Descending: true}, 1},
	} {
		b.Run(tc.name, func(b *testing.B) {
			n := tc.n
			theme := Theme{}
			cols, data := tableFixture(n)
			s, err := ui.NewSurface(900, 220, theme.Base())
			if err != nil {
				b.Fatal(err)
			}
			defer s.Close()
			state := &DataTableState{Sort: tc.sort, Revision: tc.revision}
			mount := func() {
				if err := s.Mount(theme.DataTable("table", "Inventory", state, cols, data)); err != nil {
					b.Fatal(err)
				}
			}
			mount()
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				state.Scroll.Y = float64(i%n) * 39
				mount()
			}
		})
	}
}
