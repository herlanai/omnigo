package offroad

import (
	"embed"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"log"
	"math"

	gamegpu "github.com/herlanai/omnigo/omniui/plugins/game/gpu"
	"golang.org/x/image/draw"
)

//go:embed assets/*
var textures embed.FS

//go:embed alpine.metal
var material string

// Material tags shared with alpine.metal.
const (
	solid = iota
	terrain
	fir
	sky
	paintwork
	window
	tire
	chrome
	lamp
)

func openStream() (*gamegpu.Stream, error) {
	atlas := image.NewNRGBA(image.Rect(0, 0, 3072, 2048))
	for _, tile := range []struct {
		name string
		rect image.Rectangle
	}{
		{"valley.jpg", image.Rect(0, 0, 3072, 1024)},
		{"fir.png", image.Rect(0, 1024, 1024, 2048)},
		{"gravel.jpg", image.Rect(1024, 1024, 2048, 2048)},
		{"grass.jpg", image.Rect(2048, 1024, 3072, 2048)},
	} {
		f, err := textures.Open("assets/" + tile.name)
		if err != nil {
			return nil, err
		}
		img, _, err := image.Decode(f)
		f.Close()
		if err != nil {
			return nil, fmt.Errorf("offroad: %s: %w", tile.name, err)
		}
		draw.BiLinear.Scale(atlas, tile.rect, img, img.Bounds(), draw.Src, nil)
	}
	return gamegpu.OpenStream(material, atlas)
}

// EnableMetal is called by Studio when it owns the lifetime of the session.
func (g *Race) EnableMetal() error {
	if g.gpu != nil {
		return nil
	}
	stream, err := openStream()
	if err != nil {
		return err
	}
	g.gpu = stream
	g.world.detailed = true
	return nil
}

func (g *Race) Close() {
	if g.gpu != nil {
		g.gpu.Close()
		g.gpu = nil
		g.world.detailed = false
	}
}

func (g *Race) render(width, height int) (*image.NRGBA, error) {
	camera := g.scene()
	if g.gpu != nil {
		frame, err := g.gpu.Render(camera, width, height, g.world.vertices)
		if err == nil {
			return frame, nil
		}
		log.Printf("offroad: Metal frame failed, switching to CPU: %v", err)
		g.Close()
		camera = g.scene()
	}
	if width > 2048 {
		height = max(1, height*2048/width)
		width = 2048
	}
	frame, _, err := g.renderer.Render(g.world.Scene, camera, width, height)
	return frame, err
}

func (w *landscape) vertex(p vector, tint uint32, data [4]float32) {
	c := rgb(tint)
	w.vertices = append(w.vertices, gamegpu.StreamVertex{
		Position: [4]float32{float32(p.X), float32(p.Y), float32(p.Z), float32(w.kind)},
		Color:    [4]float32{float32(c.R) / 255, float32(c.G) / 255, float32(c.B) / 255, 1},
		Data:     data,
	})
}

func (w *landscape) groundVertex(v vector) [4]float32 {
	dx := v.X - w.car.X
	dz := v.Z - w.car.Z
	return [4]float32{float32(v.X - route(-v.Z)), float32(dx*w.cos + dz*w.sin), float32(dz*w.cos - dx*w.sin), float32(w.car.Z)}
}

func (w *landscape) triangle(a, b, c vector, tint uint32) {
	var data [4]float32
	if w.kind == terrain {
		for _, v := range [...]vector{a, b, c} {
			w.vertex(v, tint, w.groundVertex(v))
			// The terrain shader uses speed to control dust behind the tires.
			w.vertices[len(w.vertices)-1].Color[3] = float32(w.speed)
		}
		return
	}
	n := b.Sub(a).Cross(c.Sub(a))
	if length := math.Sqrt(n.Dot(n)); length > 0 {
		n = n.Scale(1 / length)
	}
	data = [4]float32{float32(n.X), float32(n.Y), float32(n.Z), 0}
	for _, v := range [...]vector{a, b, c} {
		w.vertex(v, tint, data)
	}
}

func (w *landscape) evergreen(x, d, h, size float64) {
	width := size * (.17 + .11*noise(int(d*3+x)))
	w.kind = fir
	for _, uv := range [6][2]float32{{0, 0}, {1, 0}, {1, 1}, {0, 0}, {1, 1}, {0, 1}} {
		p := point(x+width*(2*float64(uv[0])-1), h+size*(1-float64(uv[1])), d)
		w.vertex(p, 0xffffff, [4]float32{uv[0], uv[1], float32(.7 + .42*noise(int(d*8+x))), 0})
	}
	w.kind = solid
}
