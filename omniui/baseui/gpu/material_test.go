package gpu

import (
	"image"
	"image/color"
	"math"
	"os"
	"runtime"
	"slices"
	"testing"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	fx "github.com/herlanai/omnigo/omniui/baseui/shader"
	"github.com/herlanai/omnigo/omniui/internal/optics"
)

// Render a live backdrop. No submitted frame is identical to its predecessor.
func materialScene(t testing.TB, width, height int, scene string) (*ui.Surface, *int) {
	t.Helper()
	s, err := ui.NewSurface(width, height, ui.NewTheme(false))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	tick := 0
	wave := fx.MustCompile("vec4(0.5+0.5*sin(u*12+phase),v,64/255,205/255)")
	light := fx.MustCompile("vec4(clamp(mix(x/width,y/height,0.4),0.1,0.9),smoothstep(-12,0,edge),sqrt(abs(cos(max(u,v)*2))),min(1,fract(-0.8)+floor(0.5)+0.6+1/0))")
	opts := fx.Options{Radius: 17, Uniforms: map[string]float32{"phase": 0}}
	lens := optics.Lens{Radius: 21, Blur: 5, Bend: 4, Tint: color.NRGBA{R: 202, G: 218, B: 244, A: 65}}
	canvas := ui.Canvas("backdrop", "Backdrop", func(p *ui.Painter, r ui.Rect) {
		for i := range 16 {
			x := r.W * float64(i) / 16
			p.Fill(ui.Rect{X: x, Y: 0, W: r.W / 16, H: r.H}, color.NRGBA{R: uint8(i*23 + tick), G: uint8(i * 11), B: uint8(210 - i*8), A: 255}, 0)
		}
		p.Fill(ui.Rect{X: r.W * .13, Y: r.H * .12, W: r.W * .6, H: r.H * .61}, color.NRGBA{R: 84, G: 45, B: 182, A: 202}, 8)
		box := ui.Rect{X: 9, Y: 13, W: r.W - 27, H: r.H - 49}
		switch scene {
		case "Shader":
			opts.Uniforms["phase"] = float32(tick%64) / 64
			if err := wave.Draw(p, box, opts); err != nil {
				t.Error(err)
			}
		case "Glass":
			lens.Paint(p, box)
		case "Layers":
			if err := light.Draw(p, box, opts); err != nil {
				t.Error(err)
			}
			lens.Paint(p, box)
			second := optics.Lens{Radius: 12, Blur: 2, Elevation: 3, Magnification: 1.3, Bend: -3, Lit: true, Light: .7}
			second.Paint(p, ui.Rect{X: 19.25, Y: 20.5, W: 45, H: 31})
		case "Clipped":
			lens.Paint(p.Clipped(ui.Rect{X: 19, Y: 17, W: r.W / 2, H: r.H / 2}), box)
		case "Wave":
			p.ShadeRounded(box, 17, func(u, v, edge float64) color.NRGBA {
				light := .5 + .5*math.Sin(u*12+float64(tick%64)/64)
				return color.NRGBA{R: uint8(255*light + .5), G: uint8(255*max(0, min(1, v)) + .5), B: 64, A: 205}
			})
		}
		p.Fill(ui.Rect{X: 21, Y: 31, W: 40, H: 16}, color.NRGBA{R: 39, G: 170, B: 69, A: 232}, 5)
	})
	if err := s.Mount(canvas); err != nil {
		t.Fatal(err)
	}
	return s, &tick
}

func checkMaterialPixels(t *testing.T, d *Device) {
	t.Helper()
	for _, scene := range []string{"Glass", "Wave", "Shader", "Layers", "Clipped"} {
		s, tick := materialScene(t, 200, 136, scene)
		for i, scale := range []float64{1, 1.25, 2} {
			*tick = i
			s.SetRenderer(nil)
			want, err := s.RenderScaled(scale, nil)
			if err != nil {
				t.Fatal(err)
			}
			s.SetRenderer(d)
			got, err := s.RenderScaled(scale, nil)
			if err != nil {
				t.Fatal(err)
			}
			compareMaterial(t, scene, scale, got, want)
		}
	}
}

func compareMaterial(t *testing.T, scene string, scale float64, got, want *image.RGBA) {
	t.Helper()
	if got.Rect != want.Rect || got.Stride != want.Stride || len(got.Pix) != len(want.Pix) {
		t.Fatal("material bounds mismatch")
	}
	worst, total, at := 0, 0, 0
	for j, v := range got.Pix {
		diff := int(v) - int(want.Pix[j])
		if diff < 0 {
			diff = -diff
		}
		total += diff
		if diff > worst {
			worst, at = diff, j
		}
	}
	t.Logf("%s scale %g, max channel delta %d at (%d,%d), mean %.5f", scene, scale, worst, at/4%got.Bounds().Dx(), at/got.Stride, float64(total)/float64(len(got.Pix)))
	if worst > 2 {
		t.Fatal("material pixel mismatch")
	}
}

func TestShaderMatchesCallback(t *testing.T) {
	s, tick := materialScene(t, 200, 136, "Shader")
	ref, phase := materialScene(t, 200, 136, "Wave")
	for i, scale := range []float64{1, 1.25, 2} {
		*tick, *phase = i, i
		got, err := s.RenderScaled(scale, nil)
		if err != nil {
			t.Fatal(err)
		}
		want, err := ref.RenderScaled(scale, nil)
		if err != nil {
			t.Fatal(err)
		}
		compareMaterial(t, "Shader vs Wave", scale, got, want)
	}
}

func TestNativeMaterials(t *testing.T) {
	if os.Getenv("OMNIGO_NATIVE_TEST") != "1" {
		t.Skip("native GPU required")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	d, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	t.Logf("backend %T", d.backend)
	checkMaterialPixels(t, d)
}

func BenchmarkMaterials(b *testing.B) {
	for _, scene := range []string{"Controls", "Glass", "Wave", "Shader"} {
		for _, name := range []string{"CPU", "Device"} {
			b.Run(scene+"/"+name, func(b *testing.B) {
				runtime.LockOSThread()
				defer runtime.UnlockOSThread()
				s, tick := materialScene(b, 800, 600, scene)
				if name == "Device" {
					if os.Getenv("OMNIGO_NATIVE_TEST") != "1" {
						b.Skip("native GPU required")
					}
					d, err := Open()
					if err != nil {
						b.Fatal(err)
					}
					defer d.Close()
					s.SetRenderer(d)
				}
				dst := image.NewRGBA(image.Rect(0, 0, 800, 600))
				draw := func() {
					*tick++
					if err := s.RenderScaledInto(dst, 1, nil); err != nil {
						b.Fatal(err)
					}
				}
				for range 5 {
					draw()
				}
				samples := make([]time.Duration, 0, 65536)
				b.ReportAllocs()
				for b.Loop() {
					start := time.Now()
					draw()
					if len(samples) < cap(samples) {
						samples = append(samples, time.Since(start))
					}
				}
				slices.Sort(samples)
				b.ReportMetric(float64(samples[len(samples)/2].Nanoseconds())/1e6, "p50-ms")
				b.ReportMetric(float64(samples[len(samples)*95/100].Nanoseconds())/1e6, "p95-ms")
			})
		}
	}
}
