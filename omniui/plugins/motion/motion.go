// Package motion offers a unified API for windowless animation, playback and export.
// Each subsystem can also be imported on its own.
package motion

import (
	"context"
	"image"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/plugins/motion/animation"
	"github.com/herlanai/omnigo/omniui/plugins/motion/audio"
	"github.com/herlanai/omnigo/omniui/plugins/motion/effects"
	"github.com/herlanai/omnigo/omniui/plugins/motion/export"
	"github.com/herlanai/omnigo/omniui/plugins/motion/media"
	"github.com/herlanai/omnigo/omniui/plugins/motion/player"
	"github.com/herlanai/omnigo/omniui/plugins/motion/timeline"
	"github.com/herlanai/omnigo/omniui/plugins/motion/transition"
)

// These aliases keep existing compositions interoperable with the subpackages.
type (
	VideoSize    = timeline.VideoSize
	Frame        = animation.Frame
	SpringConfig = animation.SpringConfig
	DrawFunc     = timeline.DrawFunc
	ViewFunc     = timeline.ViewFunc
	Composition  = timeline.Composition
	Scene        = timeline.Scene
	Layer        = timeline.Layer
	Pose         = timeline.Pose
	Playback     = timeline.Playback
	Fit          = timeline.Fit
	Renderer     = timeline.Renderer
	Effects      = effects.Settings
	Transition   = transition.Kind
	Player       = player.Player
	Cue          = media.Cue
	Captions     = media.Captions
	VideoReader  = media.VideoReader
	Options      = export.Options
)

const (
	Cover    = timeline.Cover
	Contain  = timeline.Contain
	Stretch  = timeline.Stretch
	Fade     = transition.Fade
	Wipe     = transition.Wipe
	Slide    = transition.Slide
	Dissolve = transition.Dissolve
	Iris     = transition.Iris
	Blinds   = transition.Blinds
	Diagonal = transition.Diagonal
)

func Smooth(t float64) float64                     { return animation.Smooth(t) }
func NewRenderer(c Composition) (*Renderer, error) { return timeline.NewRenderer(c) }
func NewPlayer(c Composition) (*Player, error)     { return player.New(c) }
func Preview(id string, p *Player) *ui.Element     { return player.Preview(id, p) }

func ParseCaptions(text string) (Captions, error) { return media.ParseCaptions(text) }
func OpenVideo(path string, width, height, fps int, o Options) (*VideoReader, error) {
	return media.OpenVideo(path, width, height, fps, media.Options{FFmpeg: o.FFmpeg})
}
func LoadClip(ctx context.Context, path string, width, height, fps int, o Options) ([]*image.NRGBA, error) {
	return media.LoadClip(ctx, path, width, height, fps, media.Options{FFmpeg: o.FFmpeg})
}
func LoadAudio(ctx context.Context, path string, o Options) (audio.Sound, error) {
	return media.LoadAudio(ctx, path, media.Options{FFmpeg: o.FFmpeg})
}

func Still(ctx context.Context, c Composition, index int, o Options) (*image.RGBA, error) {
	return export.Still(ctx, c, index, o)
}
func Frames(ctx context.Context, c Composition, o Options, consume func(int, *image.RGBA) error) error {
	return export.Frames(ctx, c, o, consume)
}
func Image(ctx context.Context, c Composition, index int, path string, o Options) error {
	return export.Image(ctx, c, index, path, o)
}
func Images(ctx context.Context, c Composition, pattern string, o Options) error {
	return export.Images(ctx, c, pattern, o)
}
func GIF(ctx context.Context, c Composition, path string, o Options) error {
	return export.GIF(ctx, c, path, o)
}
func Video(ctx context.Context, c Composition, path string, o Options) error {
	return export.Video(ctx, c, path, o)
}
func Audio(ctx context.Context, s audio.Sound, path string, o Options) error {
	return export.Audio(ctx, s, path, o)
}

func ParseVideoSize(value string) (VideoSize, error) { return timeline.ParseVideoSize(value) }
func VideoPresets() []VideoSize                      { return timeline.VideoPresets() }
