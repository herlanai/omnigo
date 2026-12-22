package shader_test

import (
	"image"
	"image/color"
	"math"
	"strings"
	"testing"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/baseui/internal/paintcmd"
	"github.com/herlanai/omnigo/omniui/baseui/shader"
)

func TestCompileRejectsInvalidExpressions(t *testing.T) {
	for _, source := range []string{
		"", "x", "rgb(1,0,0,1)", "vec4(0,1)", "vec4(1,2,3,4...)", "vec4(os.Exit(1),0,0,1)",
		"vec4(-1e7,0,0,1)", "vec4(1e60,0,0,1)", "vec4(0.5%2,0,0,1)", "vec4(max(0),0,0,1)",
		"vec4(a[0],0,0,1)", "vec4(func()int{return 1}(),0,0,1)", strings.Repeat(" ", 4097),
		"vec4(" + strings.Repeat("sin(", 49) + "0" + strings.Repeat(")", 49) + ",0,0,1)",
		"vec4(" + strings.Repeat("min(1,", 12) + "0" + strings.Repeat(")", 12) + ",0,0,1)",
		"vec4(" + strings.Repeat("1+", 35) + "0," + strings.Repeat("2+", 35) + "0,0,1)",
	} {
		if _, err := shader.Compile(source); err == nil {
			t.Errorf("accepted %q", source)
		}
	}
}

func TestDrawCoordinatesParametersAndClip(t *testing.T) {
	grad := shader.MustCompile("vec4(x/width, y/height, base+base,1)")
	diagnostic := shader.MustCompile("vec4(smoothstep(1,1,x)+1/0,sqrt(-0.1),clamp(floor(1.1)+fract(-0.1),0,1),1)")
	s, err := ui.NewSurface(40, 32, ui.NewTheme(false))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	c := ui.Canvas("c", "c", func(p *ui.Painter, r ui.Rect) {
		p.Fill(r, color.NRGBA{A: 255}, 0)
		area := ui.Rect{X: 4, Y: 4, W: 16, H: 16}
		for _, bad := range []shader.Options{
			{}, {Radius: -1}, {Radius: math.NaN()},
			{Uniforms: map[string]float32{"base": float32(math.Inf(1))}},
			{Uniforms: map[string]float32{"base": float32(math.NaN())}},
			{Uniforms: map[string]float32{"base": 1e7}},
		} {
			if err := grad.Draw(p, r, bad); err == nil {
				t.Error("accepted invalid parameters")
			}
		}
		if err := diagnostic.Draw(p, ui.Rect{W: math.Inf(1), H: 1}, shader.Options{}); err == nil {
			t.Error("accepted invalid rectangle")
		}
		values := shader.Options{Uniforms: map[string]float32{"base": .25}}
		if err := grad.Draw(p.Clipped(ui.Rect{X: 8, Y: 4, W: 12, H: 16}), area, values); err != nil {
			t.Error(err)
		}
		area.X += 16
		values.Uniforms["base"] = .5
		if err := grad.Draw(p, area, values); err != nil {
			t.Error(err)
		}
		if err := diagnostic.Draw(p, ui.Rect{X: 4, Y: 20, W: 8, H: 8}, shader.Options{}); err != nil {
			t.Error(err)
		}
	})
	if err = s.Mount(c); err != nil {
		t.Fatal(err)
	}
	img, err := s.Render()
	if err != nil {
		t.Fatal(err)
	}
	for pt, want := range map[image.Point]color.RGBA{
		image.Pt(7, 6): {A: 255}, image.Pt(9, 6): {R: 88, G: 40, B: 128, A: 255},
		image.Pt(25, 6): {R: 88, G: 40, B: 255, A: 255}, image.Pt(6, 22): {B: 255, A: 255},
	} {
		if got := img.RGBAAt(pt.X, pt.Y); got != want {
			t.Errorf("%v: got %v, want %v", pt, got, want)
		}
	}
}

type capture struct {
	fragment bool
	commands []paintcmd.Command
}

func (c *capture) SupportsFragments() bool { return c.fragment }
func (c *capture) RenderControls(_ *image.RGBA, frame paintcmd.Frame) error {
	c.commands = append(c.commands, frame.Commands...)
	return nil
}

func TestDrawSeparatesUniformsAcrossCommands(t *testing.T) {
	s, err := ui.NewSurface(80, 32, ui.NewTheme(true))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	program := shader.MustCompile("vec4(value,0,0,1)")
	if err = s.Mount(ui.Canvas("c", "c", func(p *ui.Painter, r ui.Rect) {
		opts := shader.Options{Uniforms: map[string]float32{"value": 0}}
		for i := range 2 {
			opts.Uniforms["value"] = float32(i)
			if err := program.Draw(p, r, opts); err != nil {
				t.Error(err)
			}
		}
		opts.Uniforms["value"] = -5
	})); err != nil {
		t.Fatal(err)
	}
	for _, fragment := range []bool{true, false} {
		device := &capture{fragment: fragment}
		s.SetRenderer(device)
		if _, err = s.Render(); err != nil {
			t.Fatal(err)
		}
		if len(device.commands) != 2 {
			t.Fatal(device.commands)
		}
		for i, c := range device.commands {
			if fragment {
				if c.Kind != paintcmd.Shader || c.Vertices[0][1] != float32(i) {
					t.Fatalf("corrupt binding %d %+v", i, c)
				}
			} else if c.Kind != paintcmd.Bitmap {
				t.Fatal("no bitmap fallback", c)
			}
		}
	}
}
