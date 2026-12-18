// Package audio builds offline stereo soundtracks from notes and recordings.
package audio

import (
	"context"
	"errors"
	"math"
	"time"
)

const SampleRate = 48000

// Sound holds interleaved left/right PCM. Treat rendered samples as immutable.
type Sound struct{ Samples []float32 }

func (s Sound) Len() int                { return len(s.Samples) / 2 }
func (s Sound) Duration() time.Duration { return time.Duration(s.Len()) * time.Second / SampleRate }

type Instrument int

const (
	Sine Instrument = iota
	Bell
	Pluck
	Bass
	Kick
	ElectricPiano
	Pad
	DrumKit // GM note numbers: kick, snare, closed/open hat, toms and crash
)

type Note struct {
	Beat, Beats float64
	MIDI        int
	Velocity    float64
}

// Patch renders a complete track into an existing interleaved stereo mix.
// Implementations receive validated note times in absolute sample frames.
type Patch interface {
	Mix(context.Context, []float32, []Event, float64, float64) error
}

type Event struct {
	Start, End, MIDI int
	Velocity         float64
}

type Track struct {
	Instrument Instrument
	Patch      Patch
	// Sample overrides the synth with a pitch-shifted one-shot recording.
	Sample    Sound
	RootMIDI  int
	Gain, Pan float64 // gain 0..8, pan -1..1
	Notes     []Note
}

// Clip places a recording, optionally looping for Duration. Zero Duration uses
// the remaining source length. All times are in the composition's timebase.
type Clip struct {
	Sound                                    Sound
	Start, Offset, Duration, FadeIn, FadeOut time.Duration
	Gain, Pan                                float64
	Loop                                     bool
}

type Composition struct {
	Tempo             float64
	Bars, BeatsPerBar int
	Duration          time.Duration // overrides Bars
	Tracks            []Track
	Clips             []Clip
	// Compose schedules bar-local notes on tracks, in order.
	Compose func(bar int, add func(track int, n Note))
}

func samples(t time.Duration) int { return int((t*SampleRate + time.Second/2) / time.Second) }
func level(gain, pan float64) (float64, float64, error) {
	if !(gain >= 0 && gain <= 8 && pan >= -1 && pan <= 1) {
		return 0, 0, errors.New("audio: invalid gain or pan")
	}
	return gain * math.Sqrt(1-max(0, pan)), gain * math.Sqrt(1+min(0, pan)), nil
}
func voice(inst Instrument, key int, hz, t, left float64) float64 {
	a := 2 * math.Pi * hz * t
	v := math.Sin(a)
	switch inst {
	case Bell:
		v = (v + .4*math.Sin(a*2.003)*math.Exp(-4*t) + .16*math.Sin(a*4.01)) * math.Exp(-2*t)
	case Pluck:
		v = (v + .35*math.Sin(a*2) + .15*math.Sin(a*3)) * math.Exp(-5*t)
	case Bass:
		v = (v + .16*math.Sin(a*2)) * (.6 + .4*math.Exp(-4*t))
	case ElectricPiano:
		v = (.77*math.Sin(a+1.6*math.Exp(-6*t)*math.Sin(2*a)) + .23*math.Sin(2.004*a)) * math.Exp(-1.7*t)
	case Pad:
		v = (.5*v + .25*math.Sin(.996*a) + .25*math.Sin(1.004*a)) * min(1, t*5, left*6)
	case DrumKit:
		v = drum(key, t)
	case Kick:
		v = math.Sin(a+25*(1-math.Exp(-32*t))) * math.Exp(-13*t)
	}
	return v * min(1, t*300, left*45)
}

// Render mixes on an absolute sample grid. A common peak gain preserves stereo balance.
func Render(ctx context.Context, c Composition) (Sound, error) {
	if err := ctx.Err(); err != nil {
		return Sound{}, err
	}
	if c.Tempo == 0 {
		c.Tempo = 120
	}
	if c.BeatsPerBar == 0 {
		c.BeatsPerBar = 4
	}
	if !(c.Tempo >= 1 && c.Tempo <= 1000) || c.Bars < 0 || c.Bars > 65536 || c.BeatsPerBar < 1 || c.BeatsPerBar > 64 {
		return Sound{}, errors.New("audio: invalid meter or tempo")
	}
	perBeat := 60 * SampleRate / c.Tempo
	if c.Duration < 0 || c.Duration > 10*time.Minute {
		return Sound{}, errors.New("audio: invalid duration")
	}
	count := samples(c.Duration)
	if c.Duration == 0 {
		count = int(math.Round(float64(c.Bars*c.BeatsPerBar) * perBeat))
	}
	if count < 1 || count > 600*SampleRate {
		return Sound{}, errors.New("audio: duration must be positive and at most ten minutes")
	}
	out := make([]float32, 2*count)
	events := make([][]Event, len(c.Tracks))
	var failure error
	play := func(track int, n Note) {
		if failure != nil {
			return
		}
		if track < 0 || track >= len(c.Tracks) || !(n.Beat >= 0 && n.Beat <= 1e6 && n.Beats > 0 && n.Beats <= 1e6 && n.MIDI >= 0 && n.MIDI <= 127 && n.Velocity >= 0 && n.Velocity <= 1) {
			failure = errors.New("audio: invalid note or track")
			return
		}
		tr := c.Tracks[track]
		hz := 440 * math.Exp2(float64(n.MIDI-69)/12)
		l, r, _ := level(tr.Gain, tr.Pan)
		start := int(math.Round(n.Beat * perBeat))
		end := int(math.Round((n.Beat + n.Beats) * perBeat))
		if tr.Patch != nil {
			if start < count && end > start && n.Velocity > 0 {
				events[track] = append(events[track], Event{start, min(end, count), n.MIDI, n.Velocity})
			}
			return
		}
		ratio := math.Exp2(float64(n.MIDI-tr.RootMIDI) / 12)
		for i := start; i < min(count, end); i++ {
			if (i-start)%4096 == 0 && ctx.Err() != nil {
				failure = ctx.Err()
				return
			}
			if tr.Sample.Len() > 0 {
				pos := float64(i-start) * ratio
				idx := int(pos)
				if idx >= tr.Sample.Len() {
					break
				}
				frac := pos - float64(idx)
				envelope := n.Velocity * min(1, float64(end-i)/240, (float64(tr.Sample.Len())-pos)/(240*ratio))
				for channel, gain := range [2]float64{l, r} {
					a := tr.Sample.Samples[2*idx+channel]
					b := tr.Sample.Samples[2*min(idx+1, tr.Sample.Len()-1)+channel]
					out[2*i+channel] += float32((float64(a)*(1-frac) + float64(b)*frac) * gain * envelope)
				}
				continue
			}
			v := n.Velocity * voice(tr.Instrument, n.MIDI, hz, float64(i-start)/SampleRate, float64(end-i)/SampleRate)
			out[2*i] += float32(l * v)
			out[2*i+1] += float32(r * v)
		}
	}
	for i, tr := range c.Tracks {
		if tr.Patch != nil && tr.Sample.Len() != 0 {
			return Sound{}, errors.New("audio: choose either a patch or a sample")
		}
		if _, _, err := level(tr.Gain, tr.Pan); err != nil || tr.Instrument < Sine || tr.Instrument > DrumKit || tr.RootMIDI < 0 || tr.RootMIDI > 127 || len(tr.Sample.Samples)%2 != 0 {
			return Sound{}, errors.New("audio: invalid track")
		}
		for _, n := range tr.Notes {
			play(i, n)
		}
	}
	if c.Compose != nil {
		for bar := range c.Bars {
			if err := ctx.Err(); err != nil {
				return Sound{}, err
			}
			c.Compose(bar, func(track int, n Note) { n.Beat += float64(bar * c.BeatsPerBar); play(track, n) })
			if failure != nil {
				break
			}
		}
	}
	if failure != nil {
		return Sound{}, failure
	}
	for i, notes := range events {
		if len(notes) == 0 {
			continue
		}
		tr := c.Tracks[i]
		l, r, _ := level(tr.Gain, tr.Pan)
		if err := tr.Patch.Mix(ctx, out, notes, l, r); err != nil {
			return Sound{}, err
		}
	}
	for _, clip := range c.Clips {
		if err := mixClip(ctx, out, clip); err != nil {
			return Sound{}, err
		}
	}
	peak := float32(1)
	for i, v := range out {
		if i%8192 == 0 && ctx.Err() != nil {
			return Sound{}, ctx.Err()
		}
		peak = max(peak, v, -v)
	}
	if !(peak <= math.MaxFloat32) {
		return Sound{}, errors.New("audio: non-finite sample")
	}
	if peak > 1 {
		for i := range out {
			out[i] /= peak
		}
	}
	return Sound{out}, ctx.Err()
}

func mixClip(ctx context.Context, out []float32, c Clip) error {
	l, r, err := level(c.Gain, c.Pan)
	if err != nil {
		return err
	}
	for _, v := range []time.Duration{c.Start, c.Offset, c.Duration, c.FadeIn, c.FadeOut} {
		if v < 0 || v > 10*time.Minute {
			return errors.New("audio: invalid clip time")
		}
	}
	start, offset, n := samples(c.Start), samples(c.Offset), samples(c.Duration)
	available := c.Sound.Len() - offset
	if available <= 0 || len(c.Sound.Samples)%2 != 0 {
		return errors.New("audio: invalid clip samples")
	}
	if c.Duration == 0 {
		n = available
	}
	if !c.Loop {
		n = min(n, available)
	}
	attack, release := samples(c.FadeIn), samples(c.FadeOut)
	for i := 0; i < min(n, len(out)/2-start); i++ {
		if i%4096 == 0 && ctx.Err() != nil {
			return ctx.Err()
		}
		gain := 1.0
		if attack > 0 {
			gain = min(gain, float64(i)/float64(attack))
		}
		if release > 0 {
			gain = min(gain, float64(n-1-i)/float64(release))
		}
		j := 2 * (offset + i%available)
		out[2*(start+i)] += c.Sound.Samples[j] * float32(l*gain)
		out[2*(start+i)+1] += c.Sound.Samples[j+1] * float32(r*gain)
	}
	return nil
}
