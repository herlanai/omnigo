package baseui

import (
	"image/color"
	"math"

	"github.com/herlanai/omnigo/omniui/baseui/internal/paintcmd"
)

func (p *Painter) acceptsFragments() bool {
	if p.batch == nil {
		return false
	}
	d, ok := p.batch.renderer.(interface{ SupportsFragments() bool })
	return ok && d.SupportsFragments()
}

// PaintFragment is the rendering hook for baseui/shader.Program.Draw.
func (p *Painter) PaintFragment(r Rect, radius float64, code paintcmd.Fragment) {
	if !code.Valid() {
		panic("baseui: invalid shader program")
	}
	if p.acceptsFragments() {
		op := p.command(r, corners(radius), color.NRGBA{})
		op.Kind = paintcmd.Shader
		op.Width = float32(p.Scale())
		op.Vertices = code
		p.batch.add(op)
		return
	}
	w, h := float32(r.W), float32(r.H)
	p.ShadeRounded(r, radius, func(u, v, edge float64) color.NRGBA {
		return sampleFragment(code, w, h, float32(u), float32(v), float32(edge))
	})
}

func fragmentQuotient(a, b float32) float32 {
	if b == 0 {
		return 0
	}
	return a / b
}

func sampleFragment(code paintcmd.Fragment, w, h, u, v, edge float32) color.NRGBA {
	var stack [paintcmd.FragmentStack]float32
	n := 0
	for _, op := range code {
		a := op[1]
		switch int(op[0]) {
		case paintcmd.X:
			a = u * w
		case paintcmd.Y:
			a = v * h
		case paintcmd.U:
			a = u
		case paintcmd.V:
			a = v
		case paintcmd.Width:
			a = w
		case paintcmd.Height:
			a = h
		case paintcmd.Edge:
			a = edge
		case paintcmd.Add:
			n -= 2
			a = stack[n] + stack[n+1]
		case paintcmd.Subtract:
			n -= 2
			a = stack[n] - stack[n+1]
		case paintcmd.Multiply:
			n -= 2
			a = stack[n] * stack[n+1]
		case paintcmd.Divide:
			n -= 2
			a = fragmentQuotient(stack[n], stack[n+1])
		case paintcmd.Minimum:
			n -= 2
			a = min(stack[n], stack[n+1])
		case paintcmd.Maximum:
			n -= 2
			a = max(stack[n], stack[n+1])
		case paintcmd.Sin:
			n--
			a = float32(math.Sin(float64(stack[n])))
		case paintcmd.Cos:
			n--
			a = float32(math.Cos(float64(stack[n])))
		case paintcmd.Abs:
			n--
			a = float32(math.Abs(float64(stack[n])))
		case paintcmd.Sqrt:
			n--
			a = float32(math.Sqrt(float64(max(0, stack[n]))))
		case paintcmd.Floor:
			n--
			a = float32(math.Floor(float64(stack[n])))
		case paintcmd.Fract:
			n--
			a = stack[n] - float32(math.Floor(float64(stack[n])))
		case paintcmd.Mix:
			n -= 3
			a = stack[n] + (stack[n+1]-stack[n])*stack[n+2]
		case paintcmd.Smoothstep:
			n -= 3
			t := min(1, max(0, fragmentQuotient(stack[n+2]-stack[n], stack[n+1]-stack[n])))
			a = t * t * (3 - 2*t)
		case paintcmd.Clamp:
			n -= 3
			a = min(stack[n+2], max(stack[n+1], stack[n]))
		}
		stack[n] = min(paintcmd.MaxScalar, max(-paintcmd.MaxScalar, a))
		n++
	}
	channel := func(x float32) uint8 { return uint8(min(1, max(0, x))*255 + .5) }
	return color.NRGBA{R: channel(stack[0]), G: channel(stack[1]), B: channel(stack[2]), A: channel(stack[3])}
}
