package terminal

import (
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"image/color"
	"testing"
)

func TestExplicitTerminalBackgroundPreservesThemeChoice(t *testing.T) {
	for _, dark := range []bool{false, true} {
		screen, err := NewScreen(20, 3)
		if err != nil {
			t.Fatal(err)
		}
		surface, err := ui.NewSurface(200, 100, ui.NewTheme(dark))
		if err != nil {
			t.Fatal(err)
		}
		background := color.NRGBA{R: 248, G: 248, B: 247, A: 255}
		if dark {
			background = color.NRGBA{R: 32, G: 33, B: 33, A: 255}
		}
		if err = surface.Mount(View("terminal", screen, ViewOptions{Background: &background})); err != nil {
			t.Fatal(err)
		}
		image, err := surface.Render()
		if err != nil {
			t.Fatal(err)
		}
		got := color.NRGBAModel.Convert(image.At(40, 10)).(color.NRGBA)
		if got != background {
			t.Fatalf("dark=%v background=%v want=%v", dark, got, background)
		}
		surface.Close()
	}
}
