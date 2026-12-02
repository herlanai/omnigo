// Package art provides original embedded environment sheets for the Studio games.
package art

import (
	"bytes"
	_ "embed"
	"image"
	"image/draw"
	"image/jpeg"
	"sync"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

//go:embed landscapes.jpg
var landscapes []byte

//go:embed interiors.jpg
var interiors []byte

type Scene int

const (
	Fairway Scene = iota
	Citadel
	Harbor
	Lighthouse
	Space
	Felt
	Cavern
	Workshop
)

func decode(data []byte) [4]*image.NRGBA {
	img, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		panic(err)
	}
	var panels [4]*image.NRGBA
	w, h := img.Bounds().Dx(), img.Bounds().Dy()/4
	for i := range panels {
		panels[i] = image.NewNRGBA(image.Rect(0, 0, w, h))
		draw.Draw(panels[i], panels[i].Bounds(), img, image.Pt(0, i*h), draw.Src)
	}
	return panels
}

var outside = sync.OnceValue(func() [4]*image.NRGBA { return decode(landscapes) })
var inside = sync.OnceValue(func() [4]*image.NRGBA { return decode(interiors) })

func Draw(p *ui.Painter, r ui.Rect, scene Scene) {
	if scene < Space {
		p.Image(r, outside()[scene], 8)
	} else {
		p.Image(r, inside()[scene-Space], 8)
	}
}
