package audio

import (
	"errors"
	"math/rand/v2"
)

type Style int

const (
	Arpeggio Style = iota
	Ballad
	Dance
	LoFi
	Cinematic
	Funk
	Jazz
)

// Arrangement creates an editable 4/4 score with separate lead, harmony,
// bass and percussion tracks. Progression holds one-based scale degrees.
type Arrangement struct {
	Tonic           int // MIDI pitch of the first degree, 36..83
	Minor           bool
	Progression     []int
	Bars            int
	Tempo           float64
	Seed            uint64
	Style           Style
	Swing, Humanize float64   // 0..1, eighth-note swing and timing/velocity variation
	Sections        []Section // optional, durations must add up to Bars
}

func Arrange(a Arrangement) (Composition, error) {
	if a.Tonic == 0 {
		a.Tonic = 60
	}
	if a.Tempo == 0 {
		a.Tempo = 120
	}
	if a.Tonic < 36 || a.Tonic > 83 || a.Bars < 1 || a.Bars > 1024 || !(a.Tempo >= 1 && a.Tempo <= 1000) || float64(a.Bars)*240/a.Tempo > 600 || a.Style < Arpeggio || a.Style > Jazz || !(a.Swing >= 0 && a.Swing <= 1 && a.Humanize >= 0 && a.Humanize <= 1) {
		return Composition{}, errors.New("audio: invalid arrangement")
	}
	scale := [7]int{0, 2, 4, 5, 7, 9, 11}
	if a.Minor {
		scale = [7]int{0, 2, 3, 5, 7, 8, 10}
	}
	if len(a.Progression) == 0 {
		a.Progression = []int{1, 5, 6, 4}
		if a.Style == Jazz {
			a.Progression = []int{2, 5, 1, 6}
		} else if a.Minor {
			a.Progression = []int{1, 6, 3, 7}
		}
	}
	for _, d := range a.Progression {
		if d < 1 || d > 7 {
			return Composition{}, errors.New("audio: expected scale degrees 1..7")
		}
	}
	c := Composition{Tempo: a.Tempo, Bars: a.Bars, BeatsPerBar: 4, Tracks: []Track{
		{Instrument: Bell, Gain: .24, Pan: -.18}, {Instrument: Pluck, Gain: .19, Pan: .2}, {Instrument: Bass, Gain: .2}, {Instrument: Kick, Gain: .24},
	}}
	pitch := func(i int) int { return a.Tonic + scale[i%7] + 12*(i/7) }
	if a.Style >= LoFi || a.Swing != 0 || a.Humanize != 0 || len(a.Sections) > 0 {
		return arrangeBand(a, c, pitch)
	}
	for bar := range a.Bars {
		random := rand.New(rand.NewPCG(a.Seed, uint64(bar)))
		root := a.Progression[bar%len(a.Progression)] - 1
		add := func(track int, beat, length float64, key int, strength float64) {
			c.Tracks[track].Notes = append(c.Tracks[track].Notes, Note{Beat: float64(bar*4) + beat, Beats: length, MIDI: key, Velocity: strength * (.9 + .1*random.Float64())})
		}
		for step := range 8 {
			beat := float64(step) / 2
			if step == 0 || step == 4 || step == 6 && a.Style != Ballad {
				key := pitch(root+2*random.IntN(3)) + 12
				if bar == a.Bars-1 && step >= 4 {
					key = a.Tonic + 12
				}
				add(0, beat, .96, key, .85)
			}
			switch a.Style {
			case Ballad, Dance:
				if a.Style == Ballad && step%4 == 0 || a.Style == Dance && step%2 == 1 {
					for k := range 3 {
						add(1, beat, []float64{0, 1.92, .42}[a.Style], pitch(root+2*k), .56)
					}
				}
			case Arpeggio:
				add(1, beat, .48, pitch(root+[...]int{0, 2, 4, 7, 4, 2, 4, 2}[step]), .78)
			}
			if step%4 == 0 {
				add(2, beat, 1.9, pitch(root)-24, .82)
			}
			if step%4 == 0 || a.Style == Dance && step%2 == 0 {
				add(3, beat, .42, 36, .8)
			}
		}
	}
	return c, nil
}
