//go:build js && wasm

package browser

import (
	"errors"
	"fmt"
	"syscall/js"
)

const vertexShader = `#version 300 es
out vec2 uv;
void main() {
 vec2 p=vec2(float((gl_VertexID<<1)&2),float(gl_VertexID&2));
 uv=vec2(p.x,1.0-p.y);
 gl_Position=vec4(2.0*p-1.0,0,1);
}`
const copyShader = `#version 300 es
precision highp float;
in vec2 uv;
uniform sampler2D frame;
out vec4 pixel;
void main(){ pixel=texture(frame,uv); }`

type presenter struct {
	ctx, gl, program, tex, clock, pixels, data js.Value
	w, h                                       int
}

func (p *presenter) open(canvas js.Value, o Options) error {
	if o.WebGL2 || o.FragmentShader != "" {
		p.gl = canvas.Call("getContext", "webgl2", map[string]any{"alpha": false, "antialias": false})
	}
	if !p.gl.Truthy() {
		if o.FragmentShader != "" {
			return errors.New("browser: shader requires WebGL2")
		}
		p.ctx = canvas.Call("getContext", "2d", map[string]any{"alpha": false})
		if !p.ctx.Truthy() {
			return errors.New("browser: no rendering context")
		}
		return nil
	}
	gl := p.gl
	frag := o.FragmentShader
	if frag == "" {
		frag = copyShader
	}
	p.program = gl.Call("createProgram")
	for _, stage := range []struct{ kind, src string }{{"VERTEX_SHADER", vertexShader}, {"FRAGMENT_SHADER", frag}} {
		shader := gl.Call("createShader", gl.Get(stage.kind))
		defer gl.Call("deleteShader", shader)
		gl.Call("shaderSource", shader, stage.src)
		gl.Call("compileShader", shader)
		if !gl.Call("getShaderParameter", shader, gl.Get("COMPILE_STATUS")).Bool() {
			return fmt.Errorf("browser: %s", gl.Call("getShaderInfoLog", shader).String())
		}
		gl.Call("attachShader", p.program, shader)
	}
	gl.Call("linkProgram", p.program)
	if !gl.Call("getProgramParameter", p.program, gl.Get("LINK_STATUS")).Bool() {
		return fmt.Errorf("browser: %s", gl.Call("getProgramInfoLog", p.program).String())
	}
	gl.Call("useProgram", p.program)
	p.clock = gl.Call("getUniformLocation", p.program, "seconds")
	p.tex = gl.Call("createTexture")
	target := gl.Get("TEXTURE_2D")
	gl.Call("bindTexture", target, p.tex)
	for _, filter := range []string{"TEXTURE_MIN_FILTER", "TEXTURE_MAG_FILTER"} {
		gl.Call("texParameteri", target, gl.Get(filter), gl.Get("LINEAR"))
	}
	for _, axis := range []string{"TEXTURE_WRAP_S", "TEXTURE_WRAP_T"} {
		gl.Call("texParameteri", target, gl.Get(axis), gl.Get("CLAMP_TO_EDGE"))
	}
	return nil
}
func (p *presenter) draw(w, h int, pix []byte, seconds float64) {
	gl := p.gl
	if p.w != w || p.h != h {
		p.w, p.h = w, h
		if gl.Truthy() {
			p.pixels = js.Global().Get("Uint8Array").New(w * h * 4)
			gl.Call("viewport", 0, 0, w, h)
			gl.Call("texImage2D", gl.Get("TEXTURE_2D"), 0, gl.Get("RGBA"), w, h, 0, gl.Get("RGBA"), gl.Get("UNSIGNED_BYTE"), js.Null())
		} else {
			p.data = p.ctx.Call("createImageData", w, h)
			p.pixels = p.data.Get("data")
		}
	}
	js.CopyBytesToJS(p.pixels, pix)
	if !gl.Truthy() {
		p.ctx.Call("putImageData", p.data, 0, 0)
		return
	}
	gl.Call("texSubImage2D", gl.Get("TEXTURE_2D"), 0, 0, 0, w, h, gl.Get("RGBA"), gl.Get("UNSIGNED_BYTE"), p.pixels)
	if p.clock.Truthy() {
		gl.Call("uniform1f", p.clock, seconds)
	}
	gl.Call("drawArrays", gl.Get("TRIANGLES"), 0, 3)
}
func (p *presenter) close() {
	if p.gl.Truthy() {
		if p.tex.Truthy() {
			p.gl.Call("deleteTexture", p.tex)
		}
		if p.program.Truthy() {
			p.gl.Call("useProgram", js.Null())
			p.gl.Call("deleteProgram", p.program)
		}
	}
	*p = presenter{}
}
