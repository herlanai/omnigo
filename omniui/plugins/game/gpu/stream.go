package gamegpu

import (
	"errors"
	"image"
	"strings"

	s "github.com/herlanai/omnigo/omniui/plugins/game/scene3d"
)

// StreamVertex is a world-space position plus two application-defined float4s.
// The fourth position component is available as an additional material tag.
type StreamVertex struct {
	Position, Color, Data [4]float32
}

// Stream draws dynamic triangle lists using a trusted application Metal fragment
// function and an immutable RGBA texture. Like Renderer it has one UI owner.
type Stream struct{ renderer Renderer }

// OpenStream compiles application source appended to game.metal. Supply
// fragment float4 material(StreamPixel p [[stage_in]], texture2d<float> atlas [[texture(0)]]).
// StreamPixel carries world, eye, color, data and a flat tag. Close after use.
func OpenStream(source string, atlas *image.NRGBA) (*Stream, error) {
	if strings.TrimSpace(source) == "" || strings.IndexByte(source, 0) >= 0 || atlas == nil {
		return nil, errors.New("gamegpu: material source and atlas required")
	}
	r, err := openRenderer(nil, atlas, source)
	if err != nil {
		return nil, err
	}
	return &Stream{renderer: *r}, nil
}

func (s *Stream) Close() { s.renderer.Close() }

// Render returns a reusable, opaque frame. Vertices are consumed synchronously.
func (stream *Stream) Render(camera s.Camera, width, height int, vertices []StreamVertex) (*image.NRGBA, error) {
	r := &stream.renderer
	if r.native == nil || len(vertices) == 0 || len(vertices)%3 != 0 || len(vertices) > 3000000 {
		return nil, errors.New("gamegpu: closed stream or invalid triangle list")
	}
	for i := range vertices {
		v := &vertices[i]
		if !valid(v.Position) || !valid(v.Color) || !valid(v.Data) {
			return nil, errors.New("gamegpu: non-finite stream vertex")
		}
	}
	r.stream = vertices
	defer func() { r.stream = nil }()
	return r.Render(Frame{Width: width, Height: height, Camera: camera})
}
