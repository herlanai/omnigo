package scene3d

import (
	"errors"
	"image"
	"image/color"
	"math"
)

// Object shares immutable geometry. Start Transform with Identity().
type Object struct {
	Mesh       *Mesh
	Transform  Transform
	CastShadow bool
}
type Light struct {
	Toward           Vec3
	Ambient, Diffuse float64
}
type Shadow struct {
	GroundY float64
	Color   color.NRGBA
}
type Fog struct {
	Near, Far float64
	Color     color.NRGBA
}

// Skybox uses +X,-X,+Y,-Y,+Z,-Z faces. Nil faces use Background.
type Skybox [6]*image.NRGBA
type World struct {
	Objects    []Object
	Background color.NRGBA
	Sky        *Skybox
	Sun        *Light
	Shadow     *Shadow
	Fog        *Fog
	Bloom      float64
}

// WorldRenderer retains buffers for one view. Its images are borrowed until
// the next call to Render or RenderSupersampled. Use one renderer per goroutine.
type WorldRenderer struct {
	cpu      Renderer
	tris     []Triangle
	glow     []float32
	resolved *image.NRGBA
}

// Terrain builds a centered, Y-up height field from row-major samples.
func Terrain(cols, rows int, spacing float64, heights []float64, tint color.NRGBA) (*Mesh, error) {
	if cols < 2 || rows < 2 || cols > 4096 || rows > 4096 || (cols-1)*(rows-1) > 500000 || len(heights) != cols*rows || !finite(spacing) || spacing <= 0 {
		return nil, errors.New("scene3d: invalid terrain")
	}
	vertices := make([]Vec3, len(heights))
	faces := make([]Face, 0, 2*(cols-1)*(rows-1))
	for i, y := range heights {
		x, z := i%cols, i/cols
		vertices[i] = Vec3{(float64(x) - float64(cols-1)/2) * spacing, y, (float64(z) - float64(rows-1)/2) * spacing}
		if x+1 < cols && z+1 < rows {
			faces = append(faces, Face{[3]int{i, i + cols, i + 1}, tint}, Face{[3]int{i + 1, i + cols, i + cols + 1}, tint})
		}
	}
	return NewMesh(vertices, faces)
}

func channel(x float64) uint8 { return uint8(min(255, max(0, x+.5))) }

func (w *WorldRenderer) Render(world World, c Camera, width, height int) (*image.NRGBA, Stats, error) {
	return w.render(world, c, width, height, false)
}

// RenderSupersampled shades a 2×2 sample grid per output pixel, including
// depth, fog and sky. It resolves coverage before bloom so the glow radius
// stays fixed in output pixels. The 2048×2048 raster budget limits output
// to 1024×1024. Stats.Pixels counts depth-passing samples, including overdraw.
func (w *WorldRenderer) RenderSupersampled(world World, c Camera, width, height int) (*image.NRGBA, Stats, error) {
	if width < 1 || height < 1 || width > 1024 || height > 1024 {
		return nil, Stats{}, errors.New("scene3d: supersampled render budget exceeded")
	}
	return w.render(world, c, width*2, height*2, true)
}

var errWorld = errors.New("scene3d: invalid world or render budget")

func (w *WorldRenderer) render(world World, c Camera, width, height int, supersample bool) (*image.NRGBA, Stats, error) {
	var light Vec3
	sun := world.Sun
	if sun != nil {
		light = sun.Toward.unit()
		if !valid(light) || light == (Vec3{}) || !finite(sun.Ambient) || !finite(sun.Diffuse) || min(sun.Ambient, sun.Diffuse) < 0 {
			return nil, Stats{}, errWorld
		}
	}
	shadow, fog := world.Shadow, world.Fog
	if shadow != nil && (light.Y <= 1e-6 || !finite(shadow.GroundY)) || fog != nil && (!finite(fog.Near) || !finite(fog.Far) || fog.Far <= fog.Near) || !finite(world.Bloom) || world.Bloom < 0 {
		return nil, Stats{}, errWorld
	}
	w.tris = w.tris[:0]
	for _, o := range world.Objects {
		if o.Mesh == nil {
			return nil, Stats{}, errWorld
		}
		cast := shadow != nil && o.CastShadow
		n := o.Mesh.FaceCount()
		if cast {
			n *= 2
		}
		start := len(w.tris)
		if n > 1000000-start {
			return nil, Stats{}, errWorld
		}
		w.tris = o.Mesh.AppendTo(w.tris, o.Transform)
		end := len(w.tris)
		for i := start; i < end; i++ {
			t := &w.tris[i]
			if sun != nil {
				normal := t.B.Sub(t.A).Cross(t.C.Sub(t.A)).unit()
				k := sun.Ambient + sun.Diffuse*max(0, normal.Dot(light))
				p := &t.Color
				p.R, p.G, p.B = channel(float64(p.R)*k), channel(float64(p.G)*k), channel(float64(p.B)*k)
			}
			if cast && max(t.A.Y, t.B.Y, t.C.Y) > shadow.GroundY {
				project := func(p Vec3) Vec3 {
					p = p.Sub(light.Scale(max(0, p.Y-shadow.GroundY) / light.Y))
					p.Y = shadow.GroundY + .0001
					return p
				}
				w.tris = append(w.tris, Triangle{project(t.A), project(t.B), project(t.C), shadow.Color})
			}
		}
	}
	img, stats, err := w.cpu.Render(Scene{Triangles: w.tris, Background: world.Background}, c, width, height)
	if err != nil {
		return nil, stats, err
	}
	if world.Sky != nil || fog != nil {
		right, up, forward, t, _ := c.Basis()
		for i, inv := range w.cpu.depth {
			x, y := i%width, i/width
			if inv == 0 {
				if world.Sky != nil {
					ray := forward.Add(right.Scale(float64(2*x+1-width) * t / float64(height))).Add(up.Scale(float64(height-2*y-1) * t / float64(height)))
					img.SetNRGBA(x, y, world.Sky.sample(ray, world.Background))
				}
			} else if fog != nil {
				k := min(1, max(0, (1/inv-fog.Near)/(fog.Far-fog.Near)))
				mix := func(a, b byte) byte { return channel(float64(a)*(1-k) + float64(b)*k) }
				p := img.Pix[i*4:]
				p[0], p[1], p[2] = mix(p[0], fog.Color.R), mix(p[1], fog.Color.G), mix(p[2], fog.Color.B)
			}
		}
	}
	if supersample {
		img = w.resolve(img)
	}
	if world.Bloom > 0 {
		w.bloom(img, world.Bloom)
	}
	return img, stats, nil
}
func (s *Skybox) sample(p Vec3, bg color.NRGBA) color.NRGBA {
	x, y, z := math.Abs(p.X), math.Abs(p.Y), math.Abs(p.Z)
	i, u, v, d := 4, p.X, -p.Y, z
	if x >= y && x >= z {
		i, u, d = 0, -p.Z, x
		if p.X < 0 {
			i, u = 1, p.Z
		}
	} else if y >= z {
		i, v, d = 2, p.Z, y
		if p.Y < 0 {
			i, v = 3, -p.Z
		}
	} else if p.Z < 0 {
		i, u = 5, -p.X
	}
	f := s[i]
	if f == nil || f.Rect.Empty() {
		return bg
	}
	tex := func(a float64, n int) int { return min(n-1, max(0, int((1+a/d)*.5*float64(n)))) }
	return f.NRGBAAt(f.Rect.Min.X+tex(u, f.Rect.Dx()), f.Rect.Min.Y+tex(v, f.Rect.Dy()))
}

// Resolve four samples per pixel in premultiplied alpha, returning straight
// NRGBA so transparent backgrounds don't bleed their RGB into silhouettes.
func (w *WorldRenderer) resolve(src *image.NRGBA) *image.NRGBA {
	bounds := image.Rect(0, 0, src.Rect.Dx()/2, src.Rect.Dy()/2)
	if w.resolved == nil || w.resolved.Rect != bounds {
		w.resolved = image.NewNRGBA(bounds)
	}
	dst := w.resolved.Pix
	for y := range bounds.Dy() {
		start := y * 2 * src.Stride
		top := src.Pix[start : start+src.Stride]
		bottom := src.Pix[start+src.Stride : start+2*src.Stride]
		for x := 0; x < len(top); x += 8 {
			a, b, c, d := int(top[x+3]), int(top[x+7]), int(bottom[x+3]), int(bottom[x+7])
			alpha := a + b + c + d
			dst[3] = byte((alpha + 2) / 4)
			switch {
			case alpha == 4*255:
				for ch := range 3 {
					i := x + ch
					dst[ch] = byte((int(top[i]) + int(top[i+4]) + int(bottom[i]) + int(bottom[i+4]) + 2) / 4)
				}
			case dst[3] == 0:
				dst[0], dst[1], dst[2] = 0, 0, 0
			default:
				for ch := range 3 {
					i := x + ch
					v := int(top[i])*a + int(top[i+4])*b + int(bottom[i])*c + int(bottom[i+4])*d
					dst[ch] = byte((v + alpha/2) / alpha)
				}
			}
			dst = dst[4:]
		}
	}
	return w.resolved
}

// Two separable five-tap passes over bright pixels. Keep only the five
// horizontal rows needed for the vertical pass. Missing taps are black.
func (w *WorldRenderer) bloom(img *image.NRGBA, strength float64) {
	width, height := img.Rect.Dx(), img.Rect.Dy()
	if cap(w.glow) < width*5 {
		w.glow = make([]float32, width*5)
	}
	var rows [5][]float32
	for i := range rows {
		rows[i] = w.glow[i*width : (i+1)*width]
	}
	for ch := range 3 {
		clear(rows[2])
		clear(rows[3])
		for y := -2; y < height; y++ {
			if y+2 < height {
				bloomRow(rows[4], img.Pix[(y+2)*img.Stride+ch:])
			} else {
				clear(rows[4])
			}
			if y >= 0 {
				dst := img.Pix[y*img.Stride : (y+1)*img.Stride]
				for x := range width {
					v := rows[0][x] + rows[1][x] + rows[2][x] + rows[3][x] + rows[4][x]
					i := x*4 + ch
					dst[i] = channel(float64(dst[i]) + strength*float64(v)/5)
				}
			}
			rows[0], rows[1], rows[2], rows[3], rows[4] = rows[1], rows[2], rows[3], rows[4], rows[0]
		}
	}
}

// Read each source channel only once. The four previous taps and the next
// highlight fit in integers; divide in float32 to preserve the original blur.
func bloomRow(dst []float32, src []byte) {
	highlight := func(x int) int {
		if x >= len(dst) {
			return 0
		}
		return max(0, int(src[x*4])-180)
	}
	a, b, c, d := 0, 0, highlight(0), highlight(1)
	for x := range dst {
		e := highlight(x + 2)
		dst[x] = float32(a+b+c+d+e) / 5
		a, b, c, d = b, c, d, e
	}
}
