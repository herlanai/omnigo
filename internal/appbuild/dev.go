package appbuild

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

// DevOptions names source paths explicitly; generated outputs must not be watched.
type DevOptions struct {
	Watch []string `json:"watch"`
	Args  []string `json:"args,omitempty"`
}

type devChild struct {
	done <-chan error
	stop func()
}

type devSession struct {
	config      string
	configWatch devWatch
	active      *devInputs
	retry       *devInputs
	child       devChild
	output      io.Writer
	run         Runner
	launch      func(context.Context, string, string, []string, io.Writer) (devChild, error)
}

type devInputs struct {
	paths []string
	watch devWatch
}

func (in *devInputs) changed(ctx context.Context) (bool, error) {
	if in == nil {
		return false, nil
	}
	return in.watch.scan(ctx, in.paths)
}

func (s *devSession) stop() {
	if s.child.stop != nil {
		s.child.stop()
		s.child = devChild{}
	}
}

func (s *devSession) inputs(ctx context.Context, dir string, c Config) (*devInputs, error) {
	if c.GOOS != runtime.GOOS || c.GOARCH != runtime.GOARCH {
		return nil, fmt.Errorf("appbuild: dev requires a host-native target")
	}
	if c.Dev == nil || len(c.Dev.Watch) == 0 {
		return nil, fmt.Errorf("appbuild: dev.watch must explicitly list source paths, excluding generated outputs")
	}
	paths := make([]string, 0, len(c.Dev.Watch))
	for _, path := range c.Dev.Watch {
		if strings.TrimSpace(path) == "" {
			return nil, fmt.Errorf("appbuild: empty dev.watch path")
		}
		paths = append(paths, resolve(dir, path))
	}
	for _, arg := range c.Dev.Args {
		if strings.ContainsRune(arg, 0) {
			return nil, fmt.Errorf("appbuild: invalid NUL in dev.args")
		}
	}
	for _, in := range []*devInputs{s.active, s.retry} {
		if in != nil && slices.Equal(in.paths, paths) {
			return in, nil
		}
	}
	in := &devInputs{paths: paths}
	_, err := in.changed(ctx)
	return in, err
}

// poll serializes scans, builds and launches. Both baselines precede the
// build, so the next tick still sees edits made while the compiler ran.
func (s *devSession) poll(ctx context.Context) error {
	initial := s.configWatch.files == nil
	configChanged, err := s.configWatch.scan(ctx, []string{s.config})
	if err != nil {
		return err
	}
	if configChanged {
		s.retry = nil
	}
	sourceChanged, err := s.active.changed(ctx)
	if err != nil {
		return err
	}
	retryChanged, err := s.retry.changed(ctx)
	if err != nil {
		return err
	}
	if !initial && !configChanged && !sourceChanged && !retryChanged {
		return nil
	}

	dir, next, err := loadConfig(s.config)
	var candidate *devInputs
	if err == nil {
		candidate, err = s.inputs(ctx, dir, next)
	}
	if err != nil {
		if initial || ctx.Err() != nil {
			return err
		}
		fmt.Fprintf(s.output, "Build failed: %v\n", err)
		return nil
	}
	binary, err := build(ctx, dir, next, s.output, s.run)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		// A fix may arrive only in a newly added root. Keep watching the
		// running application's inputs until its replacement is ready.
		if candidate != s.active {
			s.retry = candidate
		}
		fmt.Fprintf(s.output, "Build failed: %v\n", err)
		return nil
	}
	s.stop()
	if err := ctx.Err(); err != nil {
		return err
	}
	s.child, err = s.launch(ctx, dir, binary, next.Dev.Args, s.output)
	if err != nil {
		return err
	}
	s.active, s.retry = candidate, nil
	return nil
}

func Dev(ctx context.Context, config string, output io.Writer) error {
	absolute, err := filepath.Abs(config)
	if err != nil {
		return err
	}
	session := devSession{config: absolute, output: output, launch: launchDev}
	defer session.stop()
	ticker := time.NewTicker(300 * time.Millisecond)
	defer ticker.Stop()
	for {
		if err := session.poll(ctx); err != nil {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case err := <-session.child.done:
			if err != nil {
				return fmt.Errorf("application exited: %w", err)
			}
			return nil
		case <-ticker.C:
		}
	}
}
