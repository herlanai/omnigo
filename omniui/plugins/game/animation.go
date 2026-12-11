package game

import (
	"errors"
	"image"
	"math"
	"sort"
	"time"
)

// Cel selects one atlas region for a positive duration.
type Cel struct {
	Source   image.Rectangle
	Duration time.Duration
}

// Clip is immutable after construction. Multiple characters may share a
// clip and independently sample it with their own simulation clocks.
type Clip struct {
	frames []Cel
	ends   []time.Duration
}

func NewClip(frames []Cel) (*Clip, error) {
	if len(frames) == 0 {
		return nil, errors.New("game: empty animation")
	}
	c := &Clip{frames: append([]Cel(nil), frames...), ends: make([]time.Duration, len(frames))}
	var total time.Duration
	for i, f := range c.frames {
		if f.Source.Empty() || f.Duration <= 0 || f.Duration > math.MaxInt64-total {
			return nil, errors.New("game: invalid animation frame")
		}
		total += f.Duration
		c.ends[i] = total
	}
	return c, nil
}
func (c *Clip) Duration() time.Duration {
	if len(c.ends) == 0 {
		return 0
	}
	return c.ends[len(c.ends)-1]
}

// Sample clamps negative times to zero. A completed non-looping animation
// holds its last frame and returns done=true. An empty clip returns done=true.
func (c *Clip) Sample(elapsed time.Duration, loop bool) (source image.Rectangle, done bool) {
	d := c.Duration()
	if d == 0 {
		return image.Rectangle{}, true
	}
	elapsed = max(0, elapsed)
	if loop {
		elapsed %= d
	} else if elapsed >= d {
		return c.frames[len(c.frames)-1].Source, true
	}
	i := sort.Search(len(c.ends), func(i int) bool { return c.ends[i] > elapsed })
	return c.frames[i].Source, false
}
