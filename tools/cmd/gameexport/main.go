// Command gameexport stages a trusted Go game and an immutable scene in a
// temporary package, then delegates signing and DMG creation to appbuild.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/herlanai/omnigo/internal/appbuild"
	"github.com/herlanai/omnigo/omniui/plugins/game"
	"golang.org/x/mod/module"
)

type project struct {
	Name, ID, Version, Game, Scene, Icon string
	Width, Height                        int
	Licenses                             []string
}

const player = `package main
import (
 _ "embed"
 "log"
 "os"
 "github.com/herlanai/omnigo"
 app %q
)
//go:embed scene.json
var scene []byte
//go:embed icon.png
var icon []byte
func main(){
 if len(os.Args)==2 && os.Args[1]=="--validate" {
  if err:=app.Validate(scene);err!=nil{log.Fatal(err)}
  return
 }
 err:=omnigo.Run(omnigo.Options{Icon:icon, GoWindow:func(omnigo.WindowEnvironment)(omnigo.ContentWindowOptions,error){
 view,err:=app.NewPlayer(scene)
 return omnigo.ContentWindowOptions{Title:%q,Width:%d,Height:%d,View:view},err
 }})
 if err!=nil{log.Fatal(err)}
}
`

func main() {
	config := flag.String("config", "", "trusted game export JSON")
	scene := flag.String("scene", "", "override scene, relative to working directory")
	out := flag.String("out", "", "new release directory")
	check := flag.Bool("check", false, "validate game and scene without packaging")
	flag.Parse()
	if *config == "" || (!*check && *out == "") || flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := export(ctx, *config, *scene, *out, *check); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func export(ctx context.Context, config, scene, out string, check bool) error {
	raw, err := os.ReadFile(config)
	if err != nil {
		return err
	}
	var p project
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err = dec.Decode(&p); err != nil {
		return err
	}
	if dec.Decode(new(any)) != io.EOF || module.CheckImportPath(p.Game) != nil || p.Name == "" || p.Width < 1 || p.Height < 1 || p.Width > 8192 || p.Height > 8192 {
		return errors.New("invalid game configuration")
	}
	dir := filepath.Dir(config)
	if scene == "" {
		scene = filepath.Join(dir, p.Scene)
	}
	f, err := os.Open(scene)
	if err != nil {
		return err
	}
	data, err := io.ReadAll(io.LimitReader(f, (8<<20)+1))
	f.Close()
	if err != nil {
		return err
	}
	if _, err := game.DecodeScene[json.RawMessage](data); err != nil {
		return err
	}
	if err = os.MkdirAll("build", 0755); err != nil {
		return err
	}
	stage, err := os.MkdirTemp("build", "game-stage-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	at := func(name string) string { return filepath.Join(stage, name) }
	if err = os.WriteFile(at("scene.json"), data, 0600); err != nil {
		return err
	}
	src := fmt.Sprintf(player, p.Game, p.Name, p.Width, p.Height)
	if err = os.WriteFile(at("main.go"), []byte(src), 0600); err != nil {
		return err
	}
	env := append(os.Environ(), "CGO_ENABLED=0")
	if err = appbuild.Execute(ctx, ".", []string{"go", "run", "./examples/studio/cmd/appicon", "-source", filepath.Join(dir, p.Icon), "-out", at("AppIcon.icns"), "-preview", at("icon.png")}, env, os.Stdout); err != nil {
		return err
	}
	if err = appbuild.Execute(ctx, stage, []string{"go", "run", ".", "--validate"}, env, os.Stdout); err != nil {
		return fmt.Errorf("validate game: %w", err)
	}
	if check {
		return nil
	}
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		return errors.New("gameexport: packaging requires macOS arm64")
	}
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
	cfg := appbuild.Config{Package: ".", Output: "bin/player", GOOS: "darwin", GOARCH: "arm64", Bundle: &appbuild.BundleConfig{Name: p.Name, ID: p.ID, Version: p.Version, Icon: "AppIcon.icns", Licenses: licenses, Destination: destination}}
	raw, err = json.Marshal(cfg)
	if err != nil {
		return err
	}
	if err = os.WriteFile(at("omnigo.json"), raw, 0600); err != nil {
		return err
	}
	path, err := appbuild.PackageMac(ctx, at("omnigo.json"), os.Stdout)
	if err == nil {
		fmt.Println("Local ad-hoc release", path)
	}
	return err
}

// Capture licenses of linked modules and bundled assets. Applications can
// add their own notices using the Licenses list in the manifest.
func notices(ctx context.Context, stage string) ([]string, error) {
	cmd := exec.CommandContext(ctx, "go", "list", "-deps", "-f", "{{if .Module}}{{.Module.Path}}|{{.Module.Dir}}|{{.ImportPath}}{{end}}", ".")
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	cmd.Dir = stage
	cmd.Stderr = os.Stderr
	data, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	dirs := map[string]string{"go": runtime.GOROOT(), "inter": "omniui/baseui/fonts/inter", "lucide": "omniui/icon/lucide"}
	for _, line := range strings.Split(string(data), "\n") {
		parts := strings.Split(line, "|")
		if len(parts) != 3 {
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
	return result, nil
}
