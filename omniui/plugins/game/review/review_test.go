package gamereview

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

func TestReplay(t *testing.T) {
	players := 0
	player := func() (func() *ui.Element, error) {
		players++
		var clicks, frames byte
		var last time.Duration
		return func() *ui.Element {
			return ui.Column("game",
				ui.Canvas("board", "Board", func(p *ui.Painter, r ui.Rect) {
					if p.Now() > last {
						if p.Now()-last != time.Second/60 {
							t.Fatalf("jump from %s to %s", last, p.Now())
						}
						last = p.Now()
						frames++
					}
					p.Fill(r, color.NRGBA{R: clicks, G: frames, B: p.Theme().Background.B, A: 255}, 0)
				}).Height(40),
				ui.Button("go", "Go", func() { clicks++ }),
			)
		}, nil
	}
	script := []byte(`{"Steps":[{"Capture":"ready"},{"Click":"go"},{"Frames":4,"Capture":"moving"}]}`)
	dir := t.TempDir()
	if err := Run(player, 120, 100, script, dir); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "review.json"))
	if err != nil {
		t.Fatal(err)
	}
	var r report
	if err := json.Unmarshal(raw, &r); err != nil {
		t.Fatal(err)
	}
	if players != 2 || r.Width != 120 || r.Height != 100 || r.StepNS != time.Second/60 || len(r.Captures) != 4 || len(r.Steps) != 3 {
		t.Fatalf("players = %d, report = %+v", players, r)
	}
	for i, file := range []string{"ready-light.png", "moving-light.png", "ready-dark.png", "moving-dark.png"} {
		img, err := os.ReadFile(filepath.Join(dir, file))
		if err != nil {
			t.Fatal(err)
		}
		c := capture{File: file, Frame: i % 2 * 4, SHA256: fmt.Sprintf("%x", sha256.Sum256(img))}
		if r.Captures[i] != c {
			t.Fatalf("capture %d: got %+v, want %+v", i, r.Captures[i], c)
		}
		picture, err := png.Decode(bytes.NewReader(img))
		if err != nil {
			t.Fatal(err)
		}
		got := color.NRGBAModel.Convert(picture.At(10, 10))
		want := color.NRGBA{R: byte(i % 2), G: byte(c.Frame), B: ui.NewTheme(i >= 2).Background.B, A: 255}
		if got != want {
			t.Fatalf("%s: got %v, want %v", file, got, want)
		}
	}
	r.Steps[2].LightSHA256 = r.Captures[1].SHA256
	r.Steps[2].DarkSHA256 = r.Captures[3].SHA256
	again, err := json.Marshal(map[string]any{"Steps": r.Steps})
	if err != nil {
		t.Fatal(err)
	}
	if err := Run(player, 120, 100, again, t.TempDir()); err != nil {
		t.Fatalf("baseline changed: %v", err)
	}
	bad := bytes.Replace(again, []byte(r.Steps[2].DarkSHA256), bytes.Repeat([]byte{'0'}, 64), 1)
	if err := Run(player, 120, 100, bad, t.TempDir()); err == nil || !strings.Contains(err.Error(), "moving-dark.png") {
		t.Fatalf("missing hash mismatch: %v", err)
	}
}

func TestInvalidScript(t *testing.T) {
	for _, script := range []string{
		`{}`, `{"Steps":[]}`, `{"Steps":[{"Click":"add"}]}`, `{"Steps":[{"Capture":"x"}]}{}`,
		`{"Steps":[{"Capture":"x","frame":1}]}`, `{"Steps":[{"Capture":"../escape"}]}`,
		`{"Steps":[{"Capture":"x"},{"Capture":"X"}]}`, `{"Steps":[{"Capture":"x","Frames":-1}]}`,
		`{"Steps":[{"Capture":"x","Frames":3600},{"Frames":1}]}`, `{"Steps":[{"Capture":"x","DarkSHA256":"bad"}]}`,
		fmt.Sprintf(`{"Steps":[{"Frames":1},{"Capture":"x","Frames":%d}]}`, math.MaxInt),
	} {
		if _, err := parse([]byte(script), 100, 100); err == nil {
			t.Errorf("accepted %s", script)
		}
	}
	for _, size := range [][2]int{{0, 1}, {1, -1}, {1, math.MaxInt}, {8192, 8192}} {
		if _, err := parse([]byte(`{"Steps":[{"Capture":"x","Frames":60}]}`), size[0], size[1]); err == nil {
			t.Errorf("accepted %v", size)
		}
	}
}

func TestScriptLimits(t *testing.T) {
	script := func(steps, captures int) []byte {
		plan := make([]step, steps)
		for i := range plan {
			if i < captures {
				plan[i].Capture = fmt.Sprintf("frame-%d", i)
			} else {
				plan[i].Click = "fire"
			}
		}
		plan[0].Frames = 3600
		b, err := json.Marshal(map[string]any{"Steps": plan})
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	if _, err := parse(script(256, 32), 640, 480); err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][]byte{script(257, 32), script(256, 33), append(script(1, 1), bytes.Repeat([]byte{' '}, 1<<20)...)} {
		if _, err := parse(bad, 640, 480); err == nil {
			t.Fatal("accepted oversized script")
		}
	}
}

func TestUnclickable(t *testing.T) {
	player := func() (func() *ui.Element, error) {
		return func() *ui.Element {
			return ui.Column("root",
				ui.Button("disabled", "Off", nil).Disabled(true),
				ui.Button("readonly", "On", nil).ReadOnly(true),
				ui.Text("height", "").Height(200),
				ui.Button("outside", "Next", nil))
		}, nil
	}
	for _, id := range []string{"disabled", "readonly", "missing", "outside"} {
		script := fmt.Sprintf(`{"Steps":[{"Click":%q,"Capture":"x"}]}`, id)
		if err := Run(player, 120, 100, []byte(script), t.TempDir()); err == nil || !strings.Contains(err.Error(), id) {
			t.Errorf("click %q: %v", id, err)
		}
	}
}

func TestGameOutcome(t *testing.T) {
	player := func() (func() *ui.Element, error) {
		state := "ready"
		return func() *ui.Element {
			return ui.Canvas("field", "Field", func(p *ui.Painter, _ ui.Rect) {
				if p.Now() >= interval {
					state = "won"
				}
			}).Description(state)
		}, nil
	}
	for _, tc := range []struct {
		id, want string
		valid    bool
	}{{"field", "won", true}, {"field", "ready", false}, {"other", "won", false}} {
		script := fmt.Sprintf(`{"Steps":[{"Frames":1,"Expect":{"ID":%q,"Description":%q},"Capture":"final"}]}`, tc.id, tc.want)
		if err := Run(player, 100, 100, []byte(script), t.TempDir()); (err == nil) != tc.valid {
			t.Fatal(tc, err)
		}
	}
}
