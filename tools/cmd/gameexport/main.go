// Command gameexport checks, plays, reviews or packages a trusted Go game.
package main

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"time"

	"github.com/herlanai/omnigo/internal/appbuild"
	"github.com/herlanai/omnigo/omniui/plugins/game"
	"golang.org/x/mod/module"
)

type project struct {
	Name, ID, Version, Game, Scene, Icon string
	Width, Height                        int
	Licenses                             []string
}

type options struct {
	config, scene, out, review string
	check, play, watch         bool
}

//go:embed watch.go
var watcher []byte

func main() {
	var o options
	flag.StringVar(&o.config, "config", "", "trusted game export JSON")
	flag.StringVar(&o.scene, "scene", "", "override scene, relative to working directory")
	flag.StringVar(&o.out, "out", "", "new release or review directory")
	flag.BoolVar(&o.check, "check", false, "validate game and scene without packaging")
	flag.BoolVar(&o.play, "play", false, "validate and play in a local window")
	flag.BoolVar(&o.watch, "watch", false, "with -play, restart the level on valid scene edits")
	flag.StringVar(&o.review, "review", "", "replay JSON steps and capture light and dark frames")
	flag.Parse()
	if !o.valid() || flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := o.run(ctx); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func (o options) valid() bool {
	if o.config == "" || o.check && o.play || o.watch && !o.play {
		return false
	}
	if o.check || o.play {
		return o.review == "" && o.out == ""
	}
	return o.out != ""
}

func readLimited(path string, limit int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%s exceeds %d bytes", path, limit)
	}
	return data, err
}

func (o options) run(ctx context.Context) error {
	start := time.Now()
	raw, err := readLimited(o.config, 1<<20)
	if err != nil {
		return err
	}
	var p project
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err = dec.Decode(&p); err != nil {
		return err
	}
	if dec.Decode(new(any)) != io.EOF || module.CheckImportPath(p.Game) != nil || p.Name == "" || p.Width < 1 || p.Height < 1 || p.Width > 8192 || p.Height > 8192 || p.Icon == "" {
		return errors.New("invalid game configuration")
	}
	dir := filepath.Dir(o.config)
	if o.scene == "" {
		o.scene = filepath.Join(dir, p.Scene)
	}
	data, err := readLimited(o.scene, 8<<20)
	if err != nil {
		return err
	}
	scene, err := game.DecodeScene[json.RawMessage](data)
	if err != nil {
		return err
	}
	if o.out != "" {
		if _, err := os.Lstat(o.out); err == nil {
			return fmt.Errorf("gameexport: destination already exists: %s", o.out)
		} else if !os.IsNotExist(err) {
			return err
		}
	}
	release := !o.check && !o.play && o.review == ""
	if release && (runtime.GOOS != "darwin" || runtime.GOARCH != "arm64") {
		return errors.New("gameexport: packaging requires macOS arm64")
	}
	if err = os.MkdirAll("build", 0755); err != nil {
		return err
	}
	stage, err := os.MkdirTemp("build", "game-stage-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	write := func(name string, data []byte) error {
		return os.WriteFile(filepath.Join(stage, name), data, 0600)
	}
	if err = write("scene.json", data); err != nil {
		return err
	}
	svg, err := readLimited(filepath.Join(dir, p.Icon), 8<<20)
	if err != nil {
		return err
	}
	icon, hit, err := loadIcon(filepath.Join("build", "game-cache"), svg)
	if err != nil {
		return fmt.Errorf("render icon: %w", err)
	}
	if err = write("icon.png", icon.PNG); err != nil {
		return err
	}
	if err = write("main.go", p.source(release)); err != nil {
		return err
	}
	fmt.Printf("%s · %d nodes · %d resources · icon cached=%t · prepared in %s\n", p.Name, len(scene.Nodes), len(scene.Resources), hit, time.Since(start).Round(time.Millisecond))
	if release {
		if err = write("AppIcon.icns", icon.ICNS); err != nil {
			return err
		}
		report := buildReport{
			Name: p.Name, ID: p.ID, Version: p.Version, Game: p.Game, Target: runtime.GOOS + "/" + runtime.GOARCH,
			SceneSHA256: digest(data), IconSHA256: digest(svg), ConfigSHA256: digest(raw),
			Nodes: len(scene.Nodes), Resources: len(scene.Resources), IconCached: hit,
		}
		return p.packageGame(ctx, dir, stage, o.out, report, start)
	}
	// Go's own executable cache tracks every imported package. The launcher
	// reads this run's snapshot, so editing a scene doesn't require relinking.
	if err := write("watch.go", watcher); err != nil {
		return err
	}
	run := func(args ...string) error {
		cmd := append([]string{"go", "run", "-trimpath", "-buildvcs=false", "main.go", "watch.go"}, args...)
		return appbuild.Execute(ctx, stage, cmd, append(os.Environ(), "CGO_ENABLED=0"), os.Stdout)
	}
	switch {
	case o.watch:
		path, err := filepath.Abs(o.scene)
		if err != nil {
			return err
		}
		return run("play", path)
	case o.play:
		return run("play")
	case o.check:
		if err := run("check"); err != nil {
			return fmt.Errorf("validate game: %w", err)
		}
		fmt.Printf("Validated in %s\n", time.Since(start).Round(time.Millisecond))
		return nil
	default:
		script, err := readLimited(o.review, 1<<20)
		if err != nil {
			return err
		}
		if err := write("review.json", script); err != nil {
			return err
		}
		return publishReview(ctx, o.out, func(out string) error { return run("review", out) })
	}
}

func publishReview(ctx context.Context, out string, run func(string) error) error {
	dest, err := filepath.Abs(out)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(filepath.Dir(dest), ".game-review-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	if err := run(tmp); err != nil {
		return fmt.Errorf("review game: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, err := os.Lstat(dest); !os.IsNotExist(err) {
		return errors.New("gameexport: review destination appeared during replay")
	}
	if err := os.Rename(tmp, dest); err != nil {
		return err
	}
	fmt.Println("Review", dest)
	return nil
}
