// Package browser presents Go controls inside an HTML canvas on js/wasm.
// The caller owns layout of the canvas via CSS. Only the UI goroutine may
// mutate the Surface or application state.
package browser

import (
	"errors"
	"math"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

type Options struct {
	CanvasID string
	View     func() *ui.Element
	Dark     bool
	// WebGL2 prefers a texture presenter. When unavailable, standard 2D
	// rendering is used unless the application requires a fragment shader.
	WebGL2 bool
	// FragmentShader is trusted GLSL ES 3.00. It receives in vec2 uv (top-left
	// origin), uniform sampler2D frame and uniform float seconds.
	FragmentShader string
	// Ready runs after the first draw. Call invalidate on the UI goroutine
	// after changing state outside input events.
	Ready func(invalidate func())
}

func viewport(w, h int, ratio float64) (width, height int, scale float64, err error) {
	if w < 1 || h < 1 || w > 8192 || h > 8192 || int64(w)*int64(h) > 16000000 || math.IsNaN(ratio) || math.IsInf(ratio, 0) || ratio <= 0 {
		return 0, 0, 0, errors.New("browser: invalid canvas dimensions")
	}
	scale = min(4, max(1, ratio))
	for {
		width, height = int(math.Ceil(float64(w)*scale)), int(math.Ceil(float64(h)*scale))
		if width <= 8192 && height <= 8192 && int64(width)*int64(height) <= 16000000 {
			return
		}
		scale = max(1, scale*0.75)
	}
}
