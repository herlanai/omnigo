package baseui

import (
	"image/color"
	"testing"
)

func TestBoxMinimumAndOverlayScrollGeometry(t *testing.T) {
	s, err := NewSurface(400, 120, NewTheme(false))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	state := &ScrollState{}
	root := ScrollArea("scroll", state, Row("row", Button("title", "a-long-document-name.go", nil).BoxLayout(BoxLayout{MinWidth: 68})).Height(30)).HorizontalScroll(true).Height(42).OverlayScrollbars(true).AutoHideScrollbars(true)
	if err = s.Mount(root); err != nil {
		t.Fatal(err)
	}
	b, _ := s.Bounds("title")
	if b.W <= 68 {
		t.Fatalf("intrinsic minimum constrained label: %+v", b)
	}
	row, _ := s.VisibleBounds("row")
	if row.H != 30 {
		t.Fatalf("hidden scrollbar reserved a gutter: %+v", row)
	}
}
func TestIndividualBorderEdges(t *testing.T) {
	s, err := NewSurface(80, 60, NewTheme(false))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	root := Canvas("border", "", func(p *Painter, r Rect) { p.StrokeEdges(r, color.NRGBA{R: 255, A: 255}, [4]float64{0, 0, 2, 0}, 8) }).Width(60).Height(30)
	if err = s.Mount(root); err != nil {
		t.Fatal(err)
	}
	img, err := s.Render()
	if err != nil {
		t.Fatal(err)
	}
	isRed := func(x, y int) bool { c := img.RGBAAt(x, y); return c.R > 200 && c.G < 100 }
	if isRed(30, 0) || isRed(0, 15) || !isRed(30, 29) {
		t.Fatal("bottom-only border painted other edges or missed bottom")
	}
}

func TestScrollContainerSurfacePainter(t *testing.T) {
	s, err := NewSurface(120, 80, NewTheme(false))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	want := color.NRGBA{R: 248, G: 248, B: 247, A: 255}
	root := ScrollArea("tabs", &ScrollState{}, Text("title", "tab")).Height(42).WithSurfacePainter(func(p *Painter, a SurfaceAppearance) bool { p.Fill(a.Bounds, want, 0); return true }, false)
	if err = s.Mount(root); err != nil {
		t.Fatal(err)
	}
	img, err := s.Render()
	if err != nil {
		t.Fatal(err)
	}
	if got := color.NRGBAModel.Convert(img.At(70, 25)).(color.NRGBA); got != want {
		t.Fatalf("scroll background=%v want=%v", got, want)
	}
}

func TestIndependentSidebarCorners(t *testing.T) {
	s, err := NewSurface(60, 60, NewTheme(false))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	root := Canvas("asymmetric", "", func(p *Painter, r Rect) { p.FillCorners(r, color.NRGBA{R: 255, A: 255}, [4]float64{12, 0, 0, 12}) }).Width(40).Height(40)
	if err = s.Mount(root); err != nil {
		t.Fatal(err)
	}
	img, err := s.Render()
	if err != nil {
		t.Fatal(err)
	}
	red := func(x, y int) bool { c := img.RGBAAt(x, y); return c.R > 200 && c.G < 50 }
	if red(0, 0) || red(0, 39) || !red(39, 0) || !red(39, 39) {
		t.Fatal("independent left/right corners not respected")
	}
}
