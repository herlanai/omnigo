package game

import (
	"errors"
	"io/fs"
	"slices"
	"time"
)

// Assets is an owner-goroutine cache with explicit release on unload.
// Loader owns cleanup on failure. Entries are shared until Unload or Clear.
type Assets[T any] struct {
	FS      fs.FS
	Load    func(fs.FS, string) (T, error)
	Release func(T)
	loaded  map[string]T
}

func (a *Assets[T]) Get(name string) (T, error) {
	if v, ok := a.loaded[name]; ok {
		return v, nil
	}
	if !fs.ValidPath(name) || a.Load == nil || a.FS == nil {
		var zero T
		return zero, errors.New("game: invalid asset request")
	}
	v, err := a.Load(a.FS, name)
	if err == nil {
		if a.loaded == nil {
			a.loaded = make(map[string]T)
		}
		a.loaded[name] = v
	}
	return v, err
}
func (a *Assets[T]) Names() []string {
	names := make([]string, 0, len(a.loaded))
	for k := range a.loaded {
		names = append(names, k)
	}
	slices.Sort(names)
	return names
}
func (a *Assets[T]) Unload(name string) {
	if v, ok := a.loaded[name]; ok {
		delete(a.loaded, name)
		if a.Release != nil {
			a.Release(v)
		}
	}
}
func (a *Assets[T]) Clear() {
	for name := range a.loaded {
		a.Unload(name)
	}
}

type Sample struct {
	Update, Render, Frame time.Duration
	Triangles             int
}
type Profiler struct {
	samples     [120]Sample
	next, count int
}
type Report struct {
	Mean               Sample
	P95                time.Duration
	OverBudget, Frames int
}

func (p *Profiler) Record(s Sample) {
	if min(s.Update, s.Render, s.Frame) < 0 || s.Triangles < 0 {
		return
	}
	p.samples[p.next] = s
	p.next = (p.next + 1) % len(p.samples)
	p.count = min(p.count+1, len(p.samples))
}
func (p *Profiler) Report(budget time.Duration) Report {
	var r Report
	if p.count == 0 {
		return r
	}
	r.Frames = p.count
	var frames [120]time.Duration
	for i, s := range p.samples[:p.count] {
		frames[i] = s.Frame
		if s.Frame > budget {
			r.OverBudget++
		}
		r.Mean.Update += s.Update
		r.Mean.Render += s.Render
		r.Mean.Frame += s.Frame
		r.Mean.Triangles += s.Triangles
	}
	slices.Sort(frames[:p.count])
	r.P95 = frames[(p.count*95-1)/100]
	n := time.Duration(p.count)
	r.Mean.Update /= n
	r.Mean.Render /= n
	r.Mean.Frame /= n
	r.Mean.Triangles /= p.count
	return r
}
