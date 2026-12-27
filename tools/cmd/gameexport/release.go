package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/herlanai/omnigo/internal/appbuild"
)

type artifact struct {
	Path   string
	Bytes  int64
	SHA256 string
}

type buildReport struct {
	Name, ID, Version, Game, Target             string
	SceneSHA256, IconSHA256, ConfigSHA256       string
	Nodes, Resources                            int
	IconCached                                  bool
	PrepareMS, CompileMS, ValidateMS, PackageMS int64
	Artifacts                                   []artifact
}

func (p project) packageGame(ctx context.Context, dir, stage, out string, report buildReport, start time.Time) error {
	destination, err := filepath.Abs(out)
	if err != nil {
		return err
	}
	licenses, err := notices(ctx, stage)
	if err != nil {
		return err
	}
	for _, path := range p.Licenses {
		abs, err := filepath.Abs(filepath.Join(dir, path))
		if err != nil {
			return err
		}
		licenses = append(licenses, abs)
	}
	cfg := appbuild.Config{
		Package: "main.go", Output: "bin/player", GOOS: "darwin", GOARCH: "arm64",
		Bundle: &appbuild.BundleConfig{
			Name: p.Name, ID: p.ID, Version: p.Version, Icon: "AppIcon.icns",
			Licenses: licenses, Destination: destination,
		},
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	config := filepath.Join(stage, "omnigo.json")
	if err = os.WriteFile(config, raw, 0600); err != nil {
		return err
	}
	since := time.Now()
	report.PrepareMS = since.Sub(start).Milliseconds()
	opts := appbuild.PackageOptions{
		VerifyBinary: func(binary string) error {
			report.CompileMS = time.Since(since).Milliseconds()
			since = time.Now()
			if err := appbuild.Execute(ctx, stage, []string{binary, "--validate"}, os.Environ(), os.Stdout); err != nil {
				return fmt.Errorf("validate game: %w", err)
			}
			report.ValidateMS = time.Since(since).Milliseconds()
			since = time.Now()
			return nil
		},
		BeforePublish: func(release string) error {
			report.PackageMS = time.Since(since).Milliseconds()
			return report.write(release)
		},
	}
	path, err := appbuild.Package(ctx, config, opts, os.Stdout)
	if err == nil {
		fmt.Printf("Local ad-hoc release %s in %s\n", path, time.Since(start).Round(time.Millisecond))
	}
	return err
}

// Record the actual signed player and verified disk image, without changing
// the signed bundle. Paths are relative to the release directory.
func (r buildReport) write(release string) error {
	for _, path := range []string{r.Name + ".app/Contents/MacOS/app", r.Name + "-" + strings.ReplaceAll(r.Target, "/", "-") + ".dmg"} {
		f, err := os.Open(filepath.Join(release, path))
		if err != nil {
			return err
		}
		h := sha256.New()
		size, err := io.Copy(h, f)
		f.Close()
		if err != nil {
			return err
		}
		r.Artifacts = append(r.Artifacts, artifact{path, size, fmt.Sprintf("%x", h.Sum(nil))})
	}
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(release, "build.json"), append(data, '\n'), 0644)
}

// Capture licenses of linked modules and bundled assets. Applications can
// add their own notices using the Licenses list in the manifest.
func notices(ctx context.Context, stage string) ([]string, error) {
	// The player may use a different toolchain than the exporter. A CLI
	// compiled with -trimpath may also have no baked-in GOROOT at all.
	const format = `{{if .Module}}{{.Module.Path}}|{{.Module.Dir}}|{{.ImportPath}}|{{.Module.Main}}{{else if eq .ImportPath "runtime"}}go|{{.Root}}|runtime|false{{end}}`
	cmd := exec.CommandContext(ctx, "go", "list", "-deps", "-f", format, "main.go")
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	cmd.Dir = stage
	cmd.Stderr = os.Stderr
	data, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	dirs := make(map[string]string)
	for _, line := range strings.Split(string(data), "\n") {
		parts := strings.Split(line, "|")
		if len(parts) != 4 {
			continue
		}
		// Resolve bundled assets from the linked framework, including when
		// the command is run from an independent game's module.
		if parts[0] == "github.com/herlanai/omnigo" {
			dirs["inter"] = filepath.Join(parts[1], "omniui/baseui/fonts/inter")
			dirs["lucide"] = filepath.Join(parts[1], "omniui/icon/lucide")
		} else if parts[3] == "true" {
			// Private applications can specify their own terms in Licenses.
			continue
		}
		dirs[parts[0]] = parts[1]
		switch parts[2] {
		case "golang.org/x/image/font/gofont/goregular":
			dirs["gofont"] = filepath.Join(parts[1], "font/gofont")
		case "github.com/gazed/vu/physics":
			dirs["vu-physics"] = filepath.Join(parts[1], "physics")
		}
	}
	if dirs["go"] == "" || dirs["github.com/herlanai/omnigo"] == "" {
		return nil, fmt.Errorf("gameexport: unable to locate Go or OmniGo license files")
	}
	var result []string
	for name, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return nil, err
		}
		count := len(result)
		for _, e := range entries {
			stem := strings.ToLower(strings.TrimSuffix(e.Name(), filepath.Ext(e.Name())))
			if !e.Type().IsRegular() || (stem != "license" && stem != "notice" && stem != "ofl" && stem != "copying") {
				continue
			}
			data, err := os.ReadFile(filepath.Join(dir, e.Name()))
			if err != nil {
				return nil, err
			}
			target := strings.ReplaceAll(name, "/", "_") + "-" + e.Name()
			if err = os.WriteFile(filepath.Join(stage, target), data, 0644); err != nil {
				return nil, err
			}
			result = append(result, target)
		}
		if len(result) == count {
			return nil, fmt.Errorf("no license found for %s", name)
		}
	}
	slices.Sort(result)
	return result, nil
}
