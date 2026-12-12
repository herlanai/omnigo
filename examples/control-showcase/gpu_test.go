package main

import (
	"image"
	"os"
	"runtime"
	"testing"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/baseui/gpu"
)

func openGPU(t testing.TB) *gpu.Device {
	t.Helper()
	if os.Getenv("OMNIGO_TEST_CONTROL_GPU") != "1" {
		t.Skip("set OMNIGO_TEST_CONTROL_GPU=1 with a native GPU")
	}
	runtime.LockOSThread()
	t.Cleanup(runtime.UnlockOSThread)
	d, err := gpu.Open()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	return d
}
func TestDashboardGPU(t *testing.T) {
	device := openGPU(t)
	for _, dark := range []bool{false, true} {
		s, err := ui.NewSurface(1320, 1000, ui.NewTheme(dark))
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		d := newDashboard()
		for _, focus := range []bool{false, true} {
			if focus {
				s.Focus("amount")
				if err := s.Key(ui.KeyEvent{Key: "Right"}); err != nil {
					t.Fatal(err)
				}
			}
			if err = s.Mount(d.view(dark)); err != nil {
				t.Fatal(err)
			}
			s.SetRenderer(nil)
			cpu, err := s.RenderScaled(2, nil)
			if err != nil {
				t.Fatal(err)
			}
			s.SetRenderer(device)
			got, err := s.RenderScaled(2, nil)
			if err != nil {
				t.Fatal(err)
			}
			worst, at := 0, 0
			for i, c := range cpu.Pix {
				delta := int(c) - int(got.Pix[i])
				if diff := max(-delta, delta); diff > worst {
					worst, at = diff, i
				}
			}
			x, y := at%cpu.Stride/4, at/cpu.Stride
			t.Logf("dark=%v focus=%v max channel delta %d", dark, focus, worst)
			if worst > 2 {
				t.Errorf("at %d,%d CPU %v GPU %v", x, y, cpu.RGBAAt(x, y), got.RGBAAt(x, y))
			}
		}
	}
}
func BenchmarkDashboardRender2x(b *testing.B) {
	for _, name := range []string{"CPU", "GPU"} {
		b.Run(name, func(b *testing.B) {
			s, err := ui.NewSurface(1320, 1000, ui.NewTheme(false))
			if err != nil {
				b.Fatal(err)
			}
			defer s.Close()
			if name == "GPU" {
				s.SetRenderer(openGPU(b))
			}
			if err = s.Mount(newDashboard().view(false)); err != nil {
				b.Fatal(err)
			}
			dst := image.NewRGBA(image.Rect(0, 0, 2640, 2000))
			if err = s.RenderScaledInto(dst, 2, nil); err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				if err = s.RenderScaledInto(dst, 2, nil); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
