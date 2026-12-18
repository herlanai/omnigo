package film

import (
	"context"
	"os"
	"path/filepath"
	"time"

	"github.com/herlanai/omnigo/omniui/plugins/motion/audio"
	"github.com/herlanai/omnigo/omniui/plugins/motion/audio/sf2"
)

// SoundFont locates an optional Studio resource without downloading assets.
func SoundFont() string {
	if s := os.Getenv("MOTION_SF2"); s != "" {
		return s
	}
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	name := filepath.Join(filepath.Dir(exe), "..", "Resources", "GeneralUser-GS.sf2")
	if _, err = os.Stat(name); err == nil {
		return name
	}
	return ""
}

// Arrangement returns the editable notes and the corresponding GM programs.
func Arrangement(style audio.Style, seed uint64, bars int, tempo float64) (audio.Composition, []int, error) {
	swing := map[audio.Style]float64{audio.Jazz: .92, audio.LoFi: .66, audio.Funk: .18}[style]
	c, err := audio.Arrange(audio.Arrangement{Tonic: 62, Minor: style != audio.Jazz, Style: style, Bars: bars, Tempo: tempo, Seed: seed, Swing: swing, Humanize: .6})
	if err != nil {
		return audio.Composition{}, nil, err
	}
	programs := [][]int{{11, 46, 32, 0}, {40, 0, 42, 0}, {80, 4, 38, 0}, {11, 4, 33, 0}, {60, 48, 42, 0}, {66, 27, 36, 0}, {65, 0, 32, 0}}[style]
	return c, programs, nil
}

func Score(ctx context.Context, style audio.Style, seed uint64, font string, gains [4]float64) (audio.Sound, error) {
	return Soundtrack(ctx, style, seed, font, gains, 4, 120)
}

func Soundtrack(ctx context.Context, style audio.Style, seed uint64, font string, gains [4]float64, bars int, tempo float64) (audio.Sound, error) {
	c, programs, err := Arrangement(style, seed, bars, tempo)
	if err != nil {
		return audio.Sound{}, err
	}
	if font != "" {
		bank, err := sf2.Open(font)
		if err != nil {
			return audio.Sound{}, err
		}
		for i := range c.Tracks {
			number := 0
			if i == 3 {
				number = 128
			}
			c.Tracks[i].Patch, err = bank.Patch(number, programs[i])
			if err != nil {
				return audio.Sound{}, err
			}
			c.Tracks[i].Gain = [4]float64{1.55, 1.25, 2, 1.85}[i]
		}
	}
	for i, g := range gains {
		c.Tracks[i].Gain *= g
	}
	song, err := audio.Render(ctx, c)
	if err != nil {
		return audio.Sound{}, err
	}
	room := .18
	if style == audio.Cinematic {
		room = .45
	}
	return audio.Master(ctx, song, audio.MasterSettings{Reverb: room, Echo: .075, Delay: min(4*time.Second, time.Duration(float64(time.Second)*45/c.Tempo)), Compression: .55, Peak: .88, FadeIn: 4 * time.Millisecond, FadeOut: 180 * time.Millisecond})
}
