//go:build android || ios

package mobile

import (
	"fmt"
	"image"
	"math"

	"golang.org/x/mobile/exp/gl/glutil"
	"golang.org/x/mobile/gl"
)

// One tightly packed, non-mipmapped texture per native GL context. GLES 2
// permits NPOT textures with CLAMP_TO_EDGE and non-mipmap minification.
// x/mobile's nonempty Tex(Sub)Image2D calls consume the slice before returning.
type presenter struct {
	ctx      gl.Context
	info     GPUInfo
	program  gl.Program
	position gl.Attrib
	vertices gl.Buffer
	texture  gl.Texture
	size     image.Point
}

func newPresenter(ctx gl.Context) (*presenter, error) {
	program, err := glutil.CreateProgram(ctx, `
attribute vec2 position;
varying highp vec2 uv;
void main() {
    uv = vec2(0.5 + position.x * 0.5, 0.5 - position.y * 0.5);
    gl_Position = vec4(position, 0.0, 1.0);
}`, `
precision mediump float;
varying highp vec2 uv;
uniform sampler2D frame;
void main() {
    gl_FragColor = texture2D(frame, uv);
}`)
	if err != nil {
		return nil, fmt.Errorf("mobile: compile presentation shader: %w", err)
	}
	p := &presenter{ctx: ctx, program: program, info: GPUInfo{
		Vendor: ctx.GetString(gl.VENDOR), Renderer: ctx.GetString(gl.RENDERER),
		Version: ctx.GetString(gl.VERSION), MaxTextureSize: ctx.GetInteger(gl.MAX_TEXTURE_SIZE),
	}}
	ctx.UseProgram(program)
	ctx.Uniform1i(ctx.GetUniformLocation(program, "frame"), 0)
	p.position = ctx.GetAttribLocation(program, "position")
	p.vertices = ctx.CreateBuffer()
	ctx.BindBuffer(gl.ARRAY_BUFFER, p.vertices)
	// A triangle strip, signed byte coordinates in clip space.
	ctx.BufferData(gl.ARRAY_BUFFER, []byte{255, 255, 1, 255, 255, 1, 1, 1}, gl.STATIC_DRAW)
	ctx.EnableVertexAttribArray(p.position)
	ctx.VertexAttribPointer(p.position, 2, gl.BYTE, false, 0, 0)
	ctx.ActiveTexture(gl.TEXTURE0)
	p.texture = ctx.CreateTexture()
	ctx.BindTexture(gl.TEXTURE_2D, p.texture)
	ctx.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.NEAREST)
	ctx.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, gl.NEAREST)
	ctx.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_S, gl.CLAMP_TO_EDGE)
	ctx.TexParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_T, gl.CLAMP_TO_EDGE)
	ctx.Disable(gl.DEPTH_TEST)
	ctx.Enable(gl.BLEND)
	ctx.BlendFunc(gl.ONE, gl.ONE_MINUS_SRC_ALPHA)
	if code := ctx.GetError(); code != gl.NO_ERROR {
		p.release()
		return nil, fmt.Errorf("mobile: GLES setup error %#x", code)
	}
	return p, nil
}
func (p *presenter) release() {
	p.ctx.DisableVertexAttribArray(p.position)
	p.ctx.DeleteTexture(p.texture)
	p.ctx.DeleteBuffer(p.vertices)
	p.ctx.DeleteProgram(p.program)
}

func (p *presenter) draw(frame *image.RGBA, height int, insets metrics, dark bool) error {
	ctx := p.ctx
	size := frame.Rect.Size()
	if max(size.X, size.Y) > p.info.MaxTextureSize {
		return fmt.Errorf("mobile: %v exceeds GLES texture limit %d", size, p.info.MaxTextureSize)
	}
	if p.size != size {
		ctx.TexImage2D(gl.TEXTURE_2D, 0, gl.RGBA, size.X, size.Y, gl.RGBA, gl.UNSIGNED_BYTE, frame.Pix)
		if code := ctx.GetError(); code != gl.NO_ERROR {
			return fmt.Errorf("mobile: allocate GLES frame error %#x", code)
		}
		p.size = size
	} else {
		ctx.TexSubImage2D(gl.TEXTURE_2D, 0, 0, 0, size.X, size.Y, gl.RGBA, gl.UNSIGNED_BYTE, frame.Pix)
	}
	if dark {
		ctx.ClearColor(0.07, 0.07, 0.07, 1)
	} else {
		ctx.ClearColor(1, 1, 1, 1)
	}
	ctx.Clear(gl.COLOR_BUFFER_BIT)
	ctx.Viewport(int(math.Round(insets.left*insets.scale)), height-size.Y-int(math.Round(insets.top*insets.scale)), size.X, size.Y)
	ctx.DrawArrays(gl.TRIANGLE_STRIP, 0, 4)
	return nil
}
