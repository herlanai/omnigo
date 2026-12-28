package main

import (
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	c "github.com/herlanai/omnigo/omniui/ceraui"
)

func TestCompleteCatalog(t *testing.T) {
	g := newGallery()
	if len(g.demos) != 82 || len(catalog) != 82 {
		t.Fatal("expected 82 catalog entries", len(g.demos), len(catalog))
	}
	seen := map[string]bool{}
	for _, item := range catalog {
		_, public := reflect.TypeOf(g.theme).MethodByName(item.name)
		if !public || g.demos[item.name] == nil || seen[item.name] {
			t.Fatal("missing or duplicate entry", item.name)
		}
		seen[item.name] = true
	}
	for _, dark := range []bool{false, true} {
		g := newGallery()
		g.theme.Dark = dark
		s, err := ui.NewSurface(1024, 736, g.theme.Base())
		if err != nil {
			t.Fatal(err)
		}
		for i, item := range catalog {
			g.selected = i
			if err = s.Mount(g.view()); err != nil {
				t.Fatalf("mount %s: %v", item.name, err)
			}
			if err = s.Advance(time.Duration(i+1) * time.Second); err != nil {
				t.Fatal(err)
			}
			stage, ok := s.Bounds("preview/stage")
			if !ok || stage.W < 638 || stage.H < 508 {
				t.Fatalf("%s clipped preview %v", item.name, stage)
			}
			// Rasterize each independent control tree, including the initially open
			// panel state, without the native viewer's surrounding toolbar.
			if _, err = frame(g.theme, 720, 640, 1, exampleCard(item.name, item.label, g.demos[item.name](g.theme))); err != nil {
				t.Fatalf("render %s: %v", item.name, err)
			}
		}
		if err = s.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestGalleryNavigationAndTheme(t *testing.T) {
	g := newGallery()
	s, err := ui.NewSurface(1120, 800, g.theme.Base())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	mount := func() {
		if err := s.Mount(g.view()); err != nil {
			t.Fatal(err)
		}
	}
	mount()
	click := func(id string) {
		r, ok := s.Bounds(id)
		if !ok {
			t.Fatal("missing", id)
		}
		for _, kind := range []string{"down", "up"} {
			if err := s.Pointer(ui.PointerEvent{Kind: kind, X: r.X + r.W/2, Y: r.Y + r.H/2}); err != nil {
				t.Fatal(err)
			}
		}
		mount()
	}
	click("link/Calendar")
	click("mode")
	click("glaze/celadon")
	click("depth/inset")
	if g.selected != 2 || !g.theme.Dark || g.theme.Glaze != c.Celadon || g.theme.Finish != c.Inset {
		t.Fatal("gallery selection", g.selected, g.theme)
	}
	click("preview/arrow-left")
	if g.selected != 1 {
		t.Fatal("wrong page")
	}
	if !s.Focus("filter/input") {
		t.Fatal("missing search focus")
	}
	if err = s.TextInput("Dial"); err != nil {
		t.Fatal(err)
	}
	mount()
	if _, ok := s.Bounds("link/Calendar"); ok {
		t.Fatal("search did not filter")
	}
	click("link/Dial")
	if catalog[g.selected].name != "Dial" {
		t.Fatal("wrong result")
	}
}

// Optional, read-only comparison. The original site and images are never
// embedded in the component library or needed to build a consumer application.
func loadReference(t *testing.T, name string) image.Image {
	t.Helper()
	root := os.Getenv("CERA_REFERENCE_PNGS")
	if root == "" {
		t.Skip("set CERA_REFERENCE_PNGS to the decoded images directory")
	}
	f, err := os.Open(filepath.Join(root, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	src, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	return src
}

func TestStudioReference(t *testing.T) {
	src := loadReference(t, "studio")
	theme := c.Theme{}
	got, err := frame(theme, 960, 720, 1, studio(theme))
	if err != nil {
		t.Fatal(err)
	}
	if src.Bounds() != got.Bounds() {
		t.Fatal("mismatched viewports", src.Bounds(), got.Bounds())
	}
	for _, region := range []image.Rectangle{image.Rect(230, 56, 730, 564), image.Rect(287, 574, 673, 665), src.Bounds()} {
		compareRegion(t, src, got, region, region.Min, 8)
	}
}

func TestGlazeAndCompactReferences(t *testing.T) {
	// Match the dimensions of the two controls in each reference viewport.
	// Keep the surrounding web page outside the comparison.
	for _, tc := range []struct {
		name        string
		theme       c.Theme
		panel, dock image.Rectangle
	}{
		{"dark", c.Theme{Dark: true}, image.Rect(805, 157, 1280, 640), image.Rect(859, 649, 1225, 735)},
		{"celadon", c.Theme{Glaze: c.Celadon}, image.Rect(727, 166, 1150, 595), image.Rect(776, 603, 1101, 680)},
		{"mobile", c.Theme{}, image.Rect(30, 391, 360, 741), image.Rect(68, 752, 322, 814)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := loadReference(t, tc.name)
			place := func(e *ui.Element, r image.Rectangle) *ui.Element {
				return e.BoxLayout(ui.BoxLayout{Absolute: true, Left: float64(r.Min.X), Top: float64(r.Min.Y)})
			}
			body := ui.Column("root",
				place(new(uploadDemo).panel(tc.theme, true, float64(tc.panel.Dx())), tc.panel),
				place(new(dockDemo).dock(tc.theme, true, float64(tc.dock.Dx())), tc.dock),
			)
			got, err := frame(tc.theme, src.Bounds().Dx(), src.Bounds().Dy(), 1, body)
			if err != nil {
				t.Fatal(err)
			}
			for _, r := range []image.Rectangle{tc.panel, tc.dock} {
				compareRegion(t, src, got, r, r.Min, 8)
			}
		})
	}
}

func compareRegion(t *testing.T, src, got image.Image, region image.Rectangle, dest image.Point, tolerance float64) {
	t.Helper()
	if !region.In(src.Bounds()) || !region.Sub(region.Min).Add(dest).In(got.Bounds()) {
		t.Fatal("out of bounds", region, dest)
	}
	var total float64
	var different int
	for y := region.Min.Y; y < region.Max.Y; y++ {
		for x := region.Min.X; x < region.Max.X; x++ {
			r, g, b, _ := src.At(x, y).RGBA()
			r1, g1, b1, _ := got.At(x-region.Min.X+dest.X, y-region.Min.Y+dest.Y).RGBA()
			difference := math.Abs(float64(r)-float64(r1)) + math.Abs(float64(g)-float64(g1)) + math.Abs(float64(b)-float64(b1))
			if difference > 0 {
				different++
			}
			total += difference / 257
		}
	}
	mae := total / float64(region.Dx()*region.Dy()*3)
	t.Logf("%v RGB mean absolute error %.3f/255, %d different pixels", region, mae, different)
	if mae > tolerance {
		t.Errorf("large rendering difference at %v", region)
	}
}

func TestGalleryFinalFrame(t *testing.T) {
	// Desktop hosts can advance the observer after mounting a tree. Its final
	// state must schedule a replacement tree even in reduced-motion mode.
	for _, name := range []string{"UploadPanel", "Button", "Countdown"} {
		t.Run(name, func(t *testing.T) {
			g := newGallery()
			theme := g.theme.Base()
			theme.ReduceMotion = true
			s, err := ui.NewSurface(720, 640, theme)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			mount := func() {
				if err := s.Mount(exampleCard(name, name, g.demos[name](g.theme))); err != nil {
					t.Fatal(err)
				}
			}
			click := func(id string) {
				r, found := s.Bounds(id)
				if !found {
					t.Fatal(id)
				}
				for _, kind := range []string{"down", "up"} {
					if err := s.Pointer(ui.PointerEvent{Kind: kind, X: r.X + r.W*.5, Y: r.Y + r.H*.5}); err != nil {
						t.Fatal(err)
					}
				}
				mount()
			}
			mount()
			if err := s.Advance(0); err != nil {
				t.Fatal(err)
			}
			var target, label string
			switch name {
			case "UploadPanel":
				click("studio/upload/browse")
				click("studio/upload/run")
				target, label = "studio/upload/run", "已上传"
				s.SetActive(false)
				if err := s.Advance(5 * time.Second); err != nil {
					t.Fatal(err)
				}
				if delay, ok := s.NextWakeup(); ok {
					t.Fatalf("inactive upload requested a frame at %v", delay)
				}
				mount()
				if ax, ok := s.AccessibilityByID(target); !ok || ax.Label == label {
					t.Fatal("inactive simulation advanced")
				}
				s.SetActive(true)
				if _, ok := s.NextWakeup(); !ok {
					t.Fatal("reactivated upload did not resume")
				}
			case "Button":
				click("save")
				target, label = "save", "已保存"
			case "Countdown":
				click("countdown/play")
				target, label = "countdown/play", "开始"
			}
			if err := s.Advance(6 * time.Minute); err != nil {
				t.Fatal(err)
			}
			if next, ok := s.NextWakeup(); !ok || next != time.Millisecond {
				t.Fatalf("missing final frame %v %v", next, ok)
			}
			mount()
			if err := s.Advance(6*time.Minute + time.Millisecond); err != nil {
				t.Fatal(err)
			}
			if ax, ok := s.AccessibilityByID(target); !ok || ax.Label != label {
				t.Fatal("final status", ax.Label)
			}
			if delay, ok := s.NextWakeup(); ok {
				t.Fatalf("idle view still requesting frames at %v", delay)
			}
		})
	}
}

func TestCalendarAndInstrumentReferences(t *testing.T) {
	theme := c.Theme{}
	calendar, err := renderCalendar(theme, 1)
	if err != nil {
		t.Fatal(err)
	}
	dialog := image.Rect(170, 80, 590, 660)
	compareRegion(t, loadReference(t, "calendar"), calendar, dialog, dialog.Min, 15)
	ref := loadReference(t, "components")
	examples := dataExamples()
	for i, control := range []struct {
		name string
		w, h int
	}{{"Dial", 180, 180}, {"LevelSlider", 318, 80}, {"TimePicker", 190, 136}} {
		body := theme.Surface("root", ui.Row("row", examples[control.name](theme)).Height(344).BoxLayout(ui.BoxLayout{AlignItems: ui.BoxCenter, Justify: ui.BoxCenter}))
		im, err := frame(theme, 400, 478, 1, body)
		if err != nil {
			t.Fatal(err)
		}
		offset := image.Pt(control.w/2, control.h/2)
		center := image.Pt(290+430*i, 950)
		rect := image.Rectangle{Min: center.Sub(offset), Max: center.Add(offset)}
		compareRegion(t, ref, im, rect, image.Pt(200, 172).Sub(offset), 14)
	}
}
