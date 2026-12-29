// Command compare runs the same checked workloads against two local modules.
// The reference adapter is test input, never a dependency of the framework.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

type target struct {
	name, dir, adapter, binary string
	baseline                   bool
	frames                     bool
	results                    map[string][]sample
}

func main() {
	reference := flag.String("reference", "", "isolated local MyGo source directory")
	revision := flag.String("revision", "", "reference revision to record in the report")
	baseline := flag.String("baseline", "", "optional previous OmniGo checkout for the original workloads")
	out := flag.String("out", "", "new output directory (default a temporary directory under build)")
	count := flag.Int("count", 6, "rounds, rotating execution order")
	benchTime := flag.Duration("benchtime", 400*time.Millisecond, "time per case per round")
	iterations := flag.Int("iterations", 0, "exact iterations per case, overriding benchtime")
	bench := flag.String("bench", ".", "Go benchmark filter")
	frames := flag.Bool("frames", false, "measure complete CPU-rendered frames instead of document operations")
	flag.Parse()
	if *reference == "" || *count <= 0 || *benchTime <= 0 || *iterations < 0 {
		flag.Usage()
		os.Exit(2)
	}
	targets := []*target{
		{name: "OmniGo", dir: ".", adapter: "omni"},
		{name: "MyGo", dir: *reference, adapter: "reference"},
	}
	if *baseline != "" {
		targets = append(targets, &target{name: "Before", dir: *baseline, adapter: "omni", baseline: true})
	}
	for _, t := range targets {
		t.frames = *frames
	}
	duration := benchTime.String()
	if *iterations > 0 {
		duration = fmt.Sprintf("%dx", *iterations)
	}
	if err := compare(targets, *revision, *out, *bench, *count, duration); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func compare(targets []*target, revision, out, bench string, count int, benchTime string) error {
	temp, err := os.MkdirTemp("", "omnigo-comparison-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(temp)
	for _, t := range targets {
		if err := t.compile(temp); err != nil {
			return fmt.Errorf("compile %s: %w", t.name, err)
		}
	}
	if out == "" {
		if err = os.MkdirAll("build", 0755); err == nil {
			out, err = os.MkdirTemp("build", "comparison-*")
		}
	} else {
		err = os.Mkdir(out, 0755)
	}
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "Results in %s\n", out)
	raw, err := os.Create(filepath.Join(out, "raw.txt"))
	if err != nil {
		return err
	}
	defer raw.Close()
	if _, err = fmt.Fprintf(raw, "Go %s, %s/%s, CGO_ENABLED=0, GOWORK=off, GOMAXPROCS=1\nMyGo revision %s\nRounds %d, benchtime %s, filter %q\n", runtime.Version(), runtime.GOOS, runtime.GOARCH, revision, count, benchTime, bench); err != nil {
		return err
	}
	for round := range count {
		for i := range targets {
			t := targets[(round+i)%len(targets)]
			fmt.Fprintf(os.Stderr, "%d/%d %s\n", round+1, count, t.name)
			if _, err = fmt.Fprintf(raw, "\n# Round %d %s\n", round+1, t.name); err != nil {
				return err
			}
			if err = t.run(raw, bench, benchTime); err != nil {
				return fmt.Errorf("round %d %s: %w", round+1, t.name, err)
			}
		}
	}
	if err = raw.Sync(); err != nil {
		return err
	}
	var summary bytes.Buffer
	if err = report(&summary, targets, count); err != nil {
		return err
	}
	var distribution bytes.Buffer
	if err = ranges(&distribution, targets); err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(out, "ranges.csv"), distribution.Bytes(), 0644); err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(out, "summary.md"), summary.Bytes(), 0644); err != nil {
		return err
	}
	_, err = io.Copy(os.Stdout, &summary)
	return err
}

func environment() []string {
	return append(os.Environ(), "GOWORK=off", "GOFLAGS=", "CGO_ENABLED=0", "GOTOOLCHAIN=local",
		"GOOS="+runtime.GOOS, "GOARCH="+runtime.GOARCH)
}

func (t *target) compile(temp string) error {
	if _, err := os.Stat(filepath.Join(t.dir, "go.mod")); err != nil {
		return err
	}
	path := filepath.Join(temp, t.name)
	if err := os.Mkdir(path, 0700); err != nil {
		return err
	}
	t.binary = filepath.Join(path, "bench.test")
	t.results = map[string][]sample{}
	fixtures := filepath.Join("tools", "compare", "testdata")
	files := []string{"workloads_test.go", t.adapter + "_test.go"}
	if t.frames {
		fixtures = filepath.Join(fixtures, "frames")
		files = []string{"model.go", t.adapter + ".go", "frames_test.go", t.adapter + "_test.go"}
	} else if !t.baseline {
		files = append(files, "find_workloads_test.go", t.adapter+"_find_test.go")
	}
	args := []string{"test", "-mod=readonly", "-c", "-o", t.binary}
	for _, name := range files {
		source := filepath.Join(fixtures, name)
		if strings.HasPrefix(name, "reference") {
			source += ".in"
		}
		data, err := os.ReadFile(source)
		if err != nil {
			return err
		}
		dest := filepath.Join(path, name)
		if err = os.WriteFile(dest, data, 0600); err != nil {
			return err
		}
		args = append(args, dest)
	}
	// Use the exact Go installation that built this command in both trees.
	cmd := exec.Command(filepath.Join(runtime.GOROOT(), "bin", "go"), args...)
	cmd.Dir = t.dir
	cmd.Env = environment()
	cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
	return cmd.Run()
}

func (t *target) run(w io.Writer, bench string, d string) error {
	cmd := exec.Command(t.binary, "-test.run=^$", "-test.bench="+bench, "-test.benchtime="+d, "-test.benchmem", "-test.cpu=1")
	cmd.Env = append(environment(), "GOMAXPROCS=1")
	buf, err := cmd.CombinedOutput()
	if _, writeErr := w.Write(buf); writeErr != nil {
		return writeErr
	}
	if err != nil {
		return fmt.Errorf("%w\n%s", err, buf)
	}
	return collect(buf, t.results)
}
