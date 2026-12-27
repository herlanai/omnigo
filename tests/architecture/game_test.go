package architecture_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Build the CLI separately and run its generated launcher in a game's own
// module. Building inside OmniGo would hide accidental internal imports.
func TestExternalGameExport(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	write := func(file, data string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, file), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", fmt.Sprintf(`module example.com/rings
go 1.26.6
require github.com/herlanai/omnigo v0.0.0
replace github.com/herlanai/omnigo => %q
`, filepath.ToSlash(root)))
	// Local replacements don't inherit checksums. Seed the offline project
	// with the same verified sums as the repository's scaffold command.
	sums, err := os.ReadFile(filepath.Join(root, "go.sum"))
	if err != nil {
		t.Fatal(err)
	}
	write("go.sum", string(sums))
	write("game.go", externalGame)
	write("icon.svg", `<svg viewBox="0 0 10 10"><circle cx="5" cy="5" r="3" fill="#ffa000"/></svg>`)
	write("export.json", `{"Name":"Rings","Game":"example.com/rings","Scene":"scene.json","Icon":"icon.svg","Width":128,"Height":140}`)
	write("review.json", `{"Steps":[{"Click":"go","Frames":2,"Expect":{"ID":"board","Description":"running"},"Capture":"played"}]}`)
	scene := `{"Version":1,"Resources":{"ring":%d},"Nodes":[{"ID":"start","Resource":"ring"}]}`
	write("scene.json", fmt.Sprintf(scene, 12))
	write("invalid.json", fmt.Sprintf(scene, 0))

	cli := filepath.Join(dir, "gameexport.exe")
	run := func(cwd, wantError, name string, args ...string) {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), name, args...)
		cmd.Dir = cwd
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOWORK=off", "GOPROXY=off")
		out, err := cmd.CombinedOutput()
		if wantError != "" {
			if err == nil || !bytes.Contains(out, []byte(wantError)) {
				t.Fatalf("%v: expected %q, got %v\n%s", cmd.Args, wantError, err, out)
			}
		} else if err != nil {
			t.Fatalf("%v: %v\n%s", cmd.Args, err, out)
		}
	}
	run(root, "", "go", "build", "-o", cli, "./tools/cmd/gameexport")
	// Include the generated launcher's platform dependencies as well as
	// the game's own imports before invoking the CLI in read-only mode.
	run(dir, "", "go", "list", "-mod=mod", "-deps", ".", "github.com/herlanai/omnigo", "github.com/herlanai/omnigo/omniui/plugins/game/review")
	run(dir, "", cli, "-config", "export.json", "-check")
	run(dir, "", cli, "-config", "export.json", "-review", "review.json", "-out", "frames")
	// Structurally valid, rejected only by the game's own validation. A
	// cached launcher must still read the most recent scene override.
	run(dir, "ring needs three sides", cli, "-config", "export.json", "-scene", "invalid.json", "-check")

	read := func(file string) []byte {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(dir, "frames", file))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	var report struct {
		Captures []struct {
			File, SHA256 string
			Frame        int
		}
	}
	if err := json.Unmarshal(read("review.json"), &report); err != nil || len(report.Captures) != 2 {
		t.Fatal(report, err)
	}
	for i, file := range []string{"played-light.png", "played-dark.png"} {
		data := read(file)
		got := report.Captures[i]
		if got.File != file || got.Frame != 2 || got.SHA256 != fmt.Sprintf("%x", sha256.Sum256(data)) {
			t.Fatalf("incorrect capture %s: %+v", file, got)
		}
		cfg, err := png.DecodeConfig(bytes.NewReader(data))
		if err != nil || cfg.Width != 128 || cfg.Height != 140 {
			t.Fatal(cfg, err)
		}
	}
}

const externalGame = `package rings

import (
	"errors"
	"image/color"
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/plugins/game"
	s "github.com/herlanai/omnigo/omniui/plugins/game/scene3d"
)

func Validate(data []byte) error {
	scene, err := game.DecodeScene[int](data)
	if err != nil { return err }
	if scene.Resources["ring"] < 3 { return errors.New("ring needs three sides") }
	return nil
}

func NewPlayer(data []byte) (func() *ui.Element, error) {
	scene, err := game.DecodeScene[int](data)
	if err != nil { return nil, err }
	n := scene.Resources["ring"]
	tint := color.NRGBA{R:255, G:160, A:255}
	base, e1 := s.Cylinder(.2, .4, n, tint)
	tip, e2 := s.Cone(.4, .8, n, tint)
	ring, e3 := s.Torus(1, .1, n, 6, tint)
	if err := errors.Join(e1, e2, e3); err != nil { return nil, err }
	ray := s.Ray{Origin:s.Vec3{Y:2}, Direction:s.Vec3{Y:-1}}
	at, ok := ray.AtY(0)
	if !ok || at != (s.Vec3{}) { return nil, errors.New("missed ground") }
	var world s.World
	for _, m := range []*s.Mesh{base, tip, ring} {
		world.Objects = append(world.Objects, s.Object{Mesh:m, Transform:s.Identity()})
	}
	var renderer s.WorldRenderer
	img, stats, err := renderer.RenderSupersampled(world, s.DefaultCamera(), 128, 80)
	if err != nil { return nil, err }
	if stats.Pixels == 0 { return nil, errors.New("empty scene") }
	state := "ready"
	return func() *ui.Element {
		return ui.Column("game",
			ui.Canvas("board", "Board", func(p *ui.Painter, r ui.Rect) {
				p.Image(r, img, 0)
			}).Height(80).Description(state),
			ui.Button("go","Go",func(){ state = "running" }),
		)
	}, nil
}
`
