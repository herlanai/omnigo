package flight

import (
	"bytes"
	_ "embed"
	"image"
	"image/draw"
	"image/png"
	"math/rand"

	gpu "github.com/herlanai/omnigo/omniui/plugins/game/gpu"
)

//go:embed valley.metal
var shader string

//go:embed models/spruce.png
var treeImage []byte

// Periodic value noise, packed in three independent bands. Mipmap filtering
// limits shimmer on distant foliage, cliff fractures and textile weave.
func stoneTile(atlas *image.NRGBA) {
	rng := rand.New(rand.NewSource(667))
	const size = 512
	var values [size * size]float32
	for i := range values {
		values[i] = rng.Float32() - .5
	}
	ease := func(t float32) float32 { return t * t * (3 - 2*t) }
	lerp := func(a, b, t float32) float32 { return a + (b-a)*t }
	sample := func(x, y, n int) float32 {
		xx, yy := x*n/size, y*n/size
		u, v := ease(float32(x*n%size)/size), ease(float32(y*n%size)/size)
		get := func(x, y int) float32 { return values[y%n*size+x%n] }
		return lerp(lerp(get(xx, yy), get(xx+1, yy), u), lerp(get(xx, yy+1), get(xx+1, yy+1), u), v)
	}
	for y := range size {
		for x := range size {
			a, b, c, d, e, f := sample(x, y, 8), sample(x, y, 16), sample(x, y, 32), sample(x, y, 64), sample(x, y, 128), sample(x, y, 256)
			byteAt := func(f float32) byte { return byte(max(0, min(255, 128+255*f))) }
			atlas.SetNRGBA(x, y, tint{R: byteAt(.56*a + .33*b + .22*c + .15*d + .096*e + .07*f), G: byteAt(.57*d + .4*e + .24*f), B: byteAt(values[y*size+x]), A: 255})
		}
	}
}

func (g *Game) EnableMetal() error {
	if g.gpu != nil {
		return nil
	}
	tree, err := png.Decode(bytes.NewReader(treeImage))
	if err != nil {
		return err
	}
	atlas := image.NewNRGBA(image.Rect(0, 0, 1024, 1024))
	stoneTile(atlas)
	draw.Draw(atlas, image.Rect(512, 0, 1024, 1024), tree, image.Point{}, draw.Src)
	g.gpu, err = gpu.OpenStream(shader, atlas)
	return err
}
