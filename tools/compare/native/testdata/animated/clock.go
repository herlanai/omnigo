// Frame intervals are sampled on the UI thread at the start of each
// framework's animation callback. The last timed update is followed by
// a marker callback, so all measured updates have had a chance to render.
package main

import (
	"flag"
	"fmt"
	"log"
	"slices"
	"time"
)

type run struct {
	scene             string
	warm, count, step int
	first, last       time.Time
	gaps              []int64
	done              bool
}

func main() {
	var r run
	flag.StringVar(&r.scene, "scene", "", "List, ListJump, Grid, GridSingle or Wrap")
	flag.IntVar(&r.warm, "warmup", 120, "untimed updates")
	flag.IntVar(&r.count, "frames", 322, "measured updates")
	flag.Parse()
	if r.warm < 1 || r.warm > 10000 || r.count < 2 || r.count > 20000 {
		log.Fatal("invalid frame count")
	}
	r.gaps = make([]int64, r.count)
	start(&r)
}

func (r *run) next() (int, bool) {
	if r.done {
		return 0, false
	}
	now := time.Now()
	i := r.step - r.warm
	if i == 0 {
		r.first = now
		fmt.Println("start")
	} else if i > 0 {
		r.gaps[i-1] = now.Sub(r.last).Nanoseconds()
		if i == r.count {
			r.done = true
			slices.Sort(r.gaps)
			p99 := (r.count*99+99)/100 - 1
			fmt.Printf("end %d %d %d %d %d\n", r.count, now.Sub(r.first).Nanoseconds(),
				(r.gaps[(r.count-1)/2]+r.gaps[r.count/2])/2, r.gaps[p99], r.gaps[r.count-1])
			return 0, false
		}
	}
	r.last = now
	r.step++
	return r.step, true
}
