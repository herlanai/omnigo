package flight

import (
	"math"
	"math/rand"

	audio "github.com/herlanai/omnigo/omniui/plugins/game/audio"
)

type sound struct {
	muted bool
	out   audio.Output
	mixer audio.Mixer
	wind  []float32
	voice audio.Voice
	err   error
}

func (a *sound) start() {
	if a.muted || a.err != nil {
		return
	}
	if a.out == nil {
		a.out, a.err = audio.Open(&a.mixer)
		if a.err != nil {
			return
		}
		rng := rand.New(rand.NewSource(52))
		a.wind = make([]float32, audio.SampleRate*3)
		var low, mid float64
		for i := range a.wind {
			x := rng.Float64() - .5
			low += (x - low) * .009
			mid += (x - mid) * .11
			a.wind[i] = float32((low*.8 + mid*.12) * (.68 + .29*math.Sin(float64(i)*math.Pi*4/float64(len(a.wind)))))
		}
	}
	a.voice, a.err = a.mixer.Play(audio.Sound{Samples: a.wind, Gain: 1, Loop: true})
}
func (a *sound) chime(win bool) {
	if a.out == nil || a.muted {
		return
	}
	count := 1
	if win {
		count = 3
	}
	wave := make([]float32, audio.SampleRate*(count+1)/6)
	for j := range count {
		for i := range audio.SampleRate / 3 {
			t := float64(i) / audio.SampleRate
			wave[i+j*audio.SampleRate/6] += float32(.15 * math.Sin(2*math.Pi*[]float64{659, 830, 988}[j]*t) * math.Exp(-15*t) * min(1, t*150))
		}
	}
	_, a.err = a.mixer.Play(audio.Sound{Samples: wave, Gain: 1})
}
func (a *sound) stop() {
	if a.voice != 0 {
		a.mixer.Stop(a.voice)
		a.voice = 0
	}
}
func (a *sound) close() {
	a.stop()
	if a.out != nil {
		a.err = a.out.Close()
		a.out = nil
	}
}
func (a *sound) toggle(running bool) {
	a.muted = !a.muted
	if a.muted {
		a.close()
	} else if running {
		a.err = nil
		a.start()
	}
}
