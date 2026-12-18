package film

import (
	"context"
	"os"
	"path/filepath"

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

// Score revoices the same eight-second shot list with an editable four-part arrangement.
func Score(ctx context.Context, style audio.Style, seed uint64, font string, gains [4]float64) (audio.Sound, error) {
	c, err := audio.Arrange(audio.Arrangement{Tonic: 62, Minor: true, Style: style, Bars: 4, Tempo: 120, Seed: seed})
	if err != nil {
		return audio.Sound{}, err
	}
	if font != "" {
		bank, err := sf2.Open(font)
		if err != nil {
			return audio.Sound{}, err
		}
		programs := [][4]int{{11, 46, 32, 0}, {40, 0, 42, 0}, {80, 4, 38, 0}}[style]
		for i := range c.Tracks {
			number := 0
			if i == 3 {
				number = 128
			}
			c.Tracks[i].Patch, err = bank.Patch(number, programs[i])
			if err != nil {
				return audio.Sound{}, err
			}
			c.Tracks[i].Gain = 2.5
		}
	}
	for i, g := range gains {
		c.Tracks[i].Gain *= g
	}
	return audio.Render(ctx, c)
}
