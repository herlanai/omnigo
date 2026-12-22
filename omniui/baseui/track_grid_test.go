package baseui

import (
	"bytes"
	"math"
	"strconv"
	"testing"
)

func gridBounds(t *testing.T, s *Surface, id string, want Rect) {
	t.Helper()
	got, ok := s.Bounds(id)
	if !ok || got != want {
		t.Fatalf("%s got %+v, want %+v", id, got, want)
	}
}

func TestTrackGridTracksSpansAndSourceOrder(t *testing.T) {
	s := surface(t)
	columns := []Track{Fixed(80), Fr(1).Min(120), Fr(2)}
	cells := []GridCell{
		{Child: Button("first", "First", nil), RowSpan: 2},
		{Child: Button("last", "Last", nil), Row: 1, Column: 2, ColumnSpan: -1},
		{Child: Button("middle", "Middle", nil)},
		{Child: Button("other", "Other", nil)},
		{Child: Text("footer", "Footer").Height(20), ColumnSpan: -1},
	}
	root := TrackGrid("grid", GridOptions{Columns: columns, Rows: []Track{Fixed(30), Fr(1)}, ColumnGap: 10, RowGap: 5}, cells...).Width(400).Height(160)
	columns[0] = Fixed(5)
	cells[0].RowSpan = 1
	mount(t, s, root)
	gridBounds(t, s, "first", Rect{0, 0, 80, 135})
	gridBounds(t, s, "last", Rect{90, 0, 310, 30})
	gridBounds(t, s, "middle", Rect{90, 35, 120, 100})
	gridBounds(t, s, "other", Rect{220, 35, 180, 100})
	gridBounds(t, s, "footer", Rect{0, 140, 400, 20})
	for _, id := range []string{"first", "last", "middle", "other"} {
		if err := s.Key(KeyEvent{Key: "Tab"}); err != nil || s.Focused() != id {
			t.Fatalf("focus %q, %v", s.Focused(), err)
		}
	}
}

func TestTrackGridResponsiveResize(t *testing.T) {
	for _, dark := range []bool{false, true} {
		s, err := NewSurface(320, 200, NewTheme(dark))
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		calls := 0
		cells := []GridCell{{Child: Text("hidden", "Hidden").Hidden(true)}}
		for _, id := range []string{"a", "b", "c", "d"} {
			cells = append(cells, GridCell{Child: Button(id, id, func() { calls++ }).Height(28)})
		}
		cells = append(cells, GridCell{Child: Button("floating", "Top", nil).Width(10).Height(10).BoxLayout(BoxLayout{Absolute: true, Left: 4, Top: 4})})
		mount(t, s, TrackGrid("grid", GridOptions{AutoColumnWidth: 100, ColumnGap: 10, RowGap: 4}, cells...))
		gridBounds(t, s, "c", Rect{220, 0, 100, 28})
		gridBounds(t, s, "d", Rect{0, 32, 100, 28})
		click(t, s, "c")
		if err := s.Resize(210, 200); err != nil {
			t.Fatal(err)
		}
		gridBounds(t, s, "c", Rect{0, 32, 100, 28})
		gridBounds(t, s, "d", Rect{110, 32, 100, 28})
		gridBounds(t, s, "floating", Rect{4, 4, 10, 10})
		if _, ok := s.Bounds("hidden"); ok || s.Focused() != "c" || s.HitTest(50, 46) != "c" || calls != 1 {
			t.Fatal(ok, s.Focused(), calls)
		}
		if _, err := s.Render(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestTrackGridFitAlignmentAndRTL(t *testing.T) {
	s := surface(t)
	grid := TrackGrid("grid", GridOptions{
		Columns: []Track{FitContent(), Fr(1)}, Rows: []Track{Fixed(50)}, ColumnGap: 10, AlignItems: GridCenter,
	}, GridCell{Child: Text("label", "Label").Width(70).Height(20)},
		GridCell{Child: Button("action", "Go", nil).Width(50).Height(25), JustifySelf: GridEnd, AlignSelf: GridEnd},
	).Padding(10).Width(300)
	mount(t, s, Direction("rtl", RightToLeft, grid))
	gridBounds(t, s, "grid", Rect{0, 0, 300, 70})
	gridBounds(t, s, "label", Rect{220, 25, 70, 20})
	gridBounds(t, s, "action", Rect{10, 35, 50, 25})
}

func TestTrackGridMinContentAndScroll(t *testing.T) {
	s := surface(t)
	scroll := &ScrollState{}
	grid := TrackGrid("grid", GridOptions{Columns: []Track{Fr(1).MinContent(), Fr(2).MinContent(), Fixed(50)}},
		GridCell{Child: Text("both", "Both").Width(300).Height(20), ColumnSpan: 2},
		GridCell{Child: Text("fixed", "Fixed").Height(20)},
		GridCell{Child: Text("one", "1").Height(20)},
		GridCell{Child: Text("two", "2").Height(20)})
	mount(t, s, ScrollArea("view", scroll, grid).OverlayScrollbars(true).HorizontalScroll(true).Width(200))
	gridBounds(t, s, "one", Rect{0, 20, 100, 20})
	gridBounds(t, s, "two", Rect{100, 20, 200, 20})
	if x, _ := scroll.Limits(); x != 150 {
		t.Fatal(x)
	}
}

func TestTrackGridInvalidInput(t *testing.T) {
	for i, f := range []func(){
		func() { Fr(0) }, func() { Fr(math.NaN()) },
		func() { TrackGrid("g", GridOptions{Rows: []Track{Fixed(-1)}}) },
		func() { TrackGrid("g", GridOptions{Columns: []Track{Fr(1)}, AutoColumnWidth: 40}) },
		func() { TrackGrid("g", GridOptions{}, GridCell{Child: Text("x", "x"), ColumnSpan: 2}) },
		func() { TrackGrid("g", GridOptions{}, GridCell{Child: Text("x", "x"), Row: 1 << 30}) },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Fatalf("case %d", i)
				}
			}()
			f()
		}()
	}
}

func TestTrackGridExtremeWeightsAndImplicitHeight(t *testing.T) {
	s := surface(t)
	for _, factor := range []float64{math.MaxFloat64, math.SmallestNonzeroFloat64} {
		mount(t, s, Column("root", TrackGrid("grid", GridOptions{
			Columns: []Track{Fr(factor), Fr(factor)}, Rows: []Track{Fr(1), Fr(1)},
		}, GridCell{Child: Text("a", "1").Height(16)}, GridCell{Child: Text("b", "2").Height(16)},
			GridCell{Child: Text("c", "3").Height(80)})))
		gridBounds(t, s, "b", Rect{320, 0, 320, 16})
		gridBounds(t, s, "c", Rect{0, 16, 320, 80})
	}
}

func TestTrackGridEqualColumnsMatchGrid(t *testing.T) {
	s := surface(t)
	children := make([]*Element, 600)
	cells := make([]GridCell, len(children))
	for i := range children {
		children[i] = Text(strconv.Itoa(i), "1").Height(16)
		cells[i] = GridCell{Child: children[i]}
	}
	columns := make([]Track, 20)
	for i := range columns {
		columns[i] = Fr(1)
	}
	mount(t, s, Grid("root", 20, 0, children...))
	before, err := s.Render()
	if err != nil {
		t.Fatal(err)
	}
	mount(t, s, TrackGrid("root", GridOptions{Columns: columns}, cells...))
	after, err := s.Render()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before.Pix, after.Pix) {
		t.Fatal("legacy and track grids generated different pixels")
	}
}

func BenchmarkGrid600(b *testing.B) {
	for _, kind := range []string{"Rows", "Tracks"} {
		b.Run(kind, func(b *testing.B) {
			s := surface(b)
			children := make([]*Element, 600)
			cells := make([]GridCell, len(children))
			for i := range children {
				children[i] = Text(strconv.Itoa(i), "1").Height(16)
				cells[i] = GridCell{Child: children[i]}
			}
			cols := make([]Track, 20)
			for i := range cols {
				cols[i] = Fr(1)
			}
			b.ReportAllocs()
			for b.Loop() {
				var grid *Element
				if kind == "Rows" {
					grid = Grid("root", 20, 0, children...)
				} else {
					grid = TrackGrid("root", GridOptions{Columns: cols}, cells...)
				}
				mount(b, s, grid)
			}
		})
	}
}
