package mochi

import (
	"image"
	"image/color"
	"math"
	"math/rand/v2"
)

type bodyKey struct {
	style  Style
	shape  Shape
	ink    color.NRGBA
	pixels int
}

func circle(x, y, r float64) float64 { return math.Sqrt(x*x+y*y) - r }

func box(x, y, w, h, radius float64) float64 {
	dx, dy := math.Abs(x)-w+radius, math.Abs(y)-h+radius
	return circle(max(0, dx), max(0, dy), radius) + min(0, max(dx, dy))
}

// Round the joint between two lobes without introducing a seam.
func union(a, b, k float64) float64 {
	d := max(0, k-math.Abs(a-b))
	return min(a, b) - d*d/(4*k)
}

// outline is negative inside the body. Coordinates are relative to its
// center. The outer tenth of the square is reserved for the fibre tips.
func outline(shape Shape, x, y float64) float64 {
	ax := math.Abs(x)
	switch shape {
	case Circle:
		return circle(x, y, .84)
	case Pebble:
		return circle(x+.085*math.Sin(4*y), y*1.09-.09*x, .83)
	case Squircle:
		return box(x, y, .8, .8, .46)
	case Capsule:
		return box(x, y, .65, .89, .65)
	case Triangle:
		// Distance to the nearest edge or corner of the rounded triangle.
		if y < -.577*ax-.7 {
			return circle(ax, y+.7, .16)
		}
		if ax > .607 && y > .35-.577*(ax-.607) {
			return circle(ax-.607, y-.35, .16)
		}
		return max(y-.35, .866*ax-.5*y-.35) - .16
	case Hexagon:
		return max(ax, .5*ax+.866*math.Abs(y)) - .76
	case Cloud:
		top := circle(x+.075, y+.22, .53)
		base := box(x, y-.15, .87, .44, .43)
		return union(union(top, base, .17), circle(x-.41, y+.025, .4), .14)
	case Droplet:
		if y < -.237 {
			return .774*ax - .633*(y+.89)
		}
		return circle(x, y-.2, .69)
	case Square:
		return box(x, y, .78, .78, .135)
	case Diamond:
		return box((x+y)*.707, (x-y)*.707, .69, .69, .21)
	case Pentagon:
		return max(y-.72, .588*ax-.809*y-.7, .951*ax+.309*y-.7)
	case Jellyfish:
		head := box(x, y+.2, .8, .6, .53)
		legs := min(box(x, y-.46, .135, .41, .135), box(ax-.43, y-.38, .135, .38, .135))
		return union(head, legs, .17)
	case Octopus:
		head := circle(x, y+.14, .71)
		feet := min(circle(ax-.59, y-.43, .262), circle(ax-.213, y-.59, .235))
		return union(head, feet, .093)
	default: // Ghost
		head := circle(x, min(0, y+.105), .746)
		scallop := min(circle(x, y-.568, .26), circle(ax-.49, y-.52, .256))
		return max(head, min(y-.52, scallop))
	}
}

func byteOf(x float64) uint8 { return uint8(max(0, min(255, x+.5))) }

func (s *State) texture(key bodyKey) *image.NRGBA {
	if s.body != nil && s.key == key {
		return s.body
	}
	n := key.pixels
	dst := image.NewNRGBA(image.Rect(0, 0, n, n))
	for j := range n {
		y := 2*(float64(j)+.5)/float64(n) - 1
		for i := range n {
			x := 2*(float64(i)+.5)/float64(n) - 1
			d := outline(key.shape, x, y)
			a := min(1, .5-d*float64(n)*.5)
			if a <= 0 {
				continue
			}
			c := key.ink
			if key.style == Plush {
				c = lit(c, x, y, d)
			}
			c.A = byteOf(255 * a)
			dst.SetNRGBA(i, j, c)
		}
	}
	if key.style == Plush {
		fluff(dst, key)
	}
	if key.ink.A < 255 {
		for i := 3; i < len(dst.Pix); i += 4 {
			dst.Pix[i] = uint8((uint16(dst.Pix[i])*uint16(key.ink.A) + 127) / 255)
		}
	}
	s.body, s.key = dst, key
	return dst
}

// Soft key from the upper left, with a narrow backlight on the silhouette.
func lit(c color.NRGBA, x, y, d float64) color.NRGBA {
	rim := math.Exp(17 * min(0, d))
	key := -.4*x - .82*y
	shade := 1.01 + .18*key - .22*rim - .105*(x*x+y*y)
	bounce := .24*max(0, key+.1) + rim*max(0, .27+.42*key)
	channel := func(v uint8) uint8 { return byteOf(float64(v)*shade + (255-float64(v))*bounce) }
	return color.NRGBA{R: channel(c.R), G: channel(c.G), B: channel(c.B), A: 255}
}

// The fibre field is generated once in body coordinates. A fixed seed keeps
// individual strands anchored while the avatar moves or changes color.
func fluff(dst *image.NRGBA, key bodyKey) {
	n := key.pixels
	rng := rand.New(rand.NewPCG(uint64(key.shape)+1, 4521))
	random := rng.Float64
	// Root density is bounded so large avatars stay inexpensive to rebuild.
	for range min(95000, n*n/2) {
		sx, sy := random()*float64(n), random()*float64(n)
		x, y := sx*2/float64(n)-1, sy*2/float64(n)-1
		d := outline(key.shape, x, y)
		if d > 0 {
			continue
		}
		direction := .7*x + .23*math.Sin(6*y-3*x) + .16*math.Sin(14*x+5*y)
		if d > -.09 {
			// Point the outer hairs away from the actual edge, including
			// between the legs of the jellyfish and under the cloud.
			dx := outline(key.shape, x+.004, y) - d
			dy := outline(key.shape, x, y+.004) - d
			direction = math.Atan2(dx, dy)
		}
		vx, vy := math.Sincos(direction + .95*(random()-.5))
		length := max(1.5, (.012+.044*random())*float64(n))
		curve := .45 * (random() - .5)
		c := lit(key.ink, x, y, d)
		value := (random() - .48) * 80
		c.R = byteOf(float64(c.R) + value)
		c.G = byteOf(float64(c.G) + value)
		c.B = byteOf(float64(c.B) + value)
		for k := 0.; k < length; k++ {
			bend := curve * k * k / length
			px, py := sx+k*vx+bend*vy, sy+k*vy-bend*vx
			i, j := int(px), int(py)
			if i < 0 || j < 0 || i+1 >= n || j+1 >= n {
				continue
			}
			fx, fy := px-float64(i), py-float64(j)
			alpha := .75 * (1 - k/length)
			at := j*dst.Stride + 4*i
			strand(dst.Pix[at:], c, alpha*(1-fx)*(1-fy))
			strand(dst.Pix[at+4:], c, alpha*fx*(1-fy))
			strand(dst.Pix[at+dst.Stride:], c, alpha*(1-fx)*fy)
			strand(dst.Pix[at+dst.Stride+4:], c, alpha*fx*fy)
		}
	}
}

func strand(p []uint8, c color.NRGBA, a float64) {
	if a <= 0 {
		return
	}
	alpha := a + (1-a)*float64(p[3])/255
	w := a / alpha
	p[0] = byteOf(float64(p[0])*(1-w) + float64(c.R)*w)
	p[1] = byteOf(float64(p[1])*(1-w) + float64(c.G)*w)
	p[2] = byteOf(float64(p[2])*(1-w) + float64(c.B)*w)
	p[3] = byteOf(alpha * 255)
}
