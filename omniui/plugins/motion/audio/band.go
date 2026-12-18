package audio

import (
	"errors"
	"math"
	"math/rand/v2"
	"sort"
)

// Section shapes a phrase. Energy (0..1) controls dynamics and density.
// Shift moves the motif by scale steps. A Fill adds a pickup to the final bar.
type Section struct {
	Bars   int
	Energy float64
	Shift  int
	Fill   bool
}

func drum(key int, t float64) float64 {
	// Stateless noise lets a repeated stroke sound identical on any seek.
	n := uint32(math.Round(t*SampleRate)+1) * 0x9e3779b9
	n = (n ^ (n >> 16)) * 0x85ebca6b
	noise := float64(int32(n)) / 2147483648
	phase := 2 * math.Pi * t
	switch key {
	case 35, 36:
		return math.Sin(phase*51+24*(1-math.Exp(-37*t)))*math.Exp(-11*t) + noise*.23*math.Exp(-145*t)
	case 37, 38, 40:
		return .55*math.Sin(phase*186)*math.Exp(-23*t) + noise*.85*math.Exp(-16*t)
	case 42, 44, 46, 49, 51:
		decay := 54.
		if key == 46 || key == 51 {
			decay = 12
		} else if key == 49 {
			decay = 5
		}
		return (.46*noise + .14*math.Sin(phase*7363) + .11*math.Sin(phase*9417)) * math.Exp(-decay*t)
	default:
		return math.Sin(phase*440*math.Exp2(float64(key-69)/12)+5*(1-math.Exp(-20*t))) * math.Exp(-9*t)
	}
}

// Select a close inversion, minimizing total movement in the four voices.
func nearest(chord, prev [4]int) [4]int {
	best, cost := chord, math.MaxInt
	for inv := range 4 {
		for oct := -2; oct <= 1; oct++ {
			var v [4]int
			distance := 0
			for i := range v {
				v[i] = chord[(i+inv)%4] + 12*(oct+(i+inv)/4)
				distance += int(math.Abs(float64(v[i] - prev[i])))
			}
			if v[0] >= 43 && v[3] <= 85 && distance < cost {
				best, cost = v, distance
			}
		}
	}
	return best
}

func arrangeBand(a Arrangement, c Composition, pitch func(int) int) (Composition, error) {
	if len(a.Sections) == 0 {
		if a.Bars == 1 {
			a.Sections = []Section{{Bars: 1, Energy: .85}}
		} else {
			a.Sections = []Section{{Bars: a.Bars / 2, Energy: .61, Fill: true}, {Bars: a.Bars - a.Bars/2, Energy: .96, Shift: 2}}
		}
	}
	remaining := a.Bars
	for _, s := range a.Sections {
		if s.Bars < 1 || s.Bars > remaining || !(s.Energy >= 0 && s.Energy <= 1) || s.Shift < -7 || s.Shift > 7 {
			return Composition{}, errors.New("audio: invalid section")
		}
		remaining -= s.Bars
	}
	if remaining != 0 {
		return Composition{}, errors.New("audio: sections do not cover score")
	}
	c.Tracks[3].Instrument = DrumKit
	c.Tracks[1].Instrument = ElectricPiano
	if a.Style == Cinematic || a.Style == Ballad {
		c.Tracks[1].Instrument = Pad
	}
	if a.Style == Funk || a.Style == Jazz {
		c.Tracks[0].Instrument = ElectricPiano
	}
	motif := [8]int{4, 2, 1, 0, 2, 4, 6, 4}
	theme := rand.New(rand.NewPCG(a.Seed, 0xbadc0de))
	for _, i := range []int{1, 2, 5, 6} {
		motif[i] += theme.IntN(3) - 1
	}
	previous := [4]int{52, 56, 60, 64}
	bar := 0
	for _, section := range a.Sections {
		for local := range section.Bars {
			rng := rand.New(rand.NewPCG(a.Seed, uint64(bar)))
			root := a.Progression[bar%len(a.Progression)] - 1
			last := bar == a.Bars-1
			if last {
				root = 0
			}
			chord := nearest([4]int{pitch(root), pitch(root + 2), pitch(root + 4), pitch(root + 6)}, previous)
			previous = chord
			add := func(track, step, key int, length, velocity float64) {
				// Piecewise time warp fixes quarter-note anchors even at full swing.
				beat := float64(step) / 4
				beat += a.Swing * float64([4]int{0, 1, 2, 1}[step%4]) / 12
				beat += (rng.Float64() - .5) * .04 * a.Humanize
				start := float64(4*bar) + max(0., beat)
				vel := velocity * (.48 + .52*section.Energy) * (1 + (rng.Float64()-.5)*.25*a.Humanize)
				c.Tracks[track].Notes = append(c.Tracks[track].Notes, Note{Beat: start, Beats: min(length, float64(a.Bars*4)-start), MIDI: key, Velocity: min(1., vel)})
			}
			lead := []int{0, 3, 6, 10, 12}
			comp := []int{0, 7, 10}
			bass := []int{0, 6, 10}
			kicks := []int{0, 7, 10}
			switch a.Style {
			case Cinematic, Ballad:
				lead = []int{0, 6, 8}
				comp = []int{0}
				bass = []int{0, 8}
				kicks = []int{0, 8}
			case Jazz:
				lead = []int{0, 2, 6, 8, 10, 14}
				comp = []int{0, 6, 12}
				bass = []int{0, 4, 8, 12}
				kicks = []int{0, 10}
			case Funk:
				lead = []int{0, 3, 7, 9, 11, 14}
				comp = []int{2, 5, 7, 11, 14}
				bass = []int{0, 3, 6, 7, 10, 13, 15}
				kicks = []int{0, 3, 6, 10, 14}
			case Dance:
				lead = []int{0, 4, 6, 10, 12, 14}
				comp = []int{2, 6, 10, 14}
				bass = []int{0, 2, 6, 8, 10, 14}
				kicks = []int{0, 4, 8, 12}
			case Arpeggio:
				comp = []int{0, 2, 4, 6, 8, 10, 12, 14}
			}
			for i, step := range lead {
				if last && step >= 8 {
					break
				}
				if section.Energy < .7 && i%2 == 1 {
					continue
				}
				degree := root + motif[(i+local%2*3)%8] + section.Shift
				key := pitch(degree + 7)
				for key > 89 {
					key -= 12
				}
				for key < 60 {
					key += 12
				}
				length := .37
				if a.Style == Cinematic || a.Style == Ballad {
					length = 1.4
				}
				if i+1 < len(lead) {
					length = min(length, float64(lead[i+1]-step)/4-.05)
				}
				add(0, step, key, length, .79)
			}
			if last {
				add(0, 8, a.Tonic+12, 1.85, .83)
			}
			for i, step := range comp {
				if a.Style == Arpeggio {
					add(1, step, chord[i%4], .4, .73)
					continue
				}
				length := .64
				switch a.Style {
				case Ballad, Cinematic:
					length = 3.95
				case Funk, Dance:
					length = .23
				case LoFi:
					length = 1.13
				}
				for j, key := range chord {
					add(1, step, key, length, .52-.035*float64(j))
				}
			}
			for i, step := range bass {
				key := pitch(root+[]int{0, 4, 7, 2}[i%4]) - 24
				for key < 31 {
					key += 12
				}
				for key > 54 {
					key -= 12
				}
				stop := 16
				if i+1 < len(bass) {
					stop = bass[i+1]
				}
				add(2, step, key, float64(stop-step)*.205, .84)
			}
			for _, step := range kicks {
				add(3, step, 36, .43, .92)
			}
			if a.Style == Cinematic {
				add(3, 0, 49, 2, .55)
				if section.Energy > .75 {
					add(3, 10, 45, .65, .74)
					add(3, 14, 41, .46, .83)
				}
			} else {
				for _, step := range []int{4, 12} {
					add(3, step, 38, .36, .77)
				}
				for step := 0; step < 16; step += 2 {
					if section.Energy < .7 && step%4 == 0 {
						continue
					}
					key := 42
					if a.Style == Jazz {
						key = 51
					} else if step == 14 {
						key = 46
					}
					add(3, step, key, .24, .36+.16*float64(step%4)/2)
				}
			}
			if section.Fill && local == section.Bars-1 && !last {
				for i, key := range []int{38, 47, 45} {
					add(3, 13+i, key, .21, .57+.12*float64(i))
				}
			}
			bar++
		}
	}
	for i := range c.Tracks {
		notes := c.Tracks[i].Notes
		sort.SliceStable(notes, func(i, j int) bool { return notes[i].Beat < notes[j].Beat })
		// End repeated pitches before the next onset, including after swing.
		var next [128]float64
		for j := len(notes) - 1; j >= 0; j-- {
			n := &notes[j]
			if at := next[n.MIDI]; at > n.Beat {
				n.Beats = min(n.Beats, at-n.Beat)
			}
			next[n.MIDI] = n.Beat
		}
	}
	return c, nil
}
