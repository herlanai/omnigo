package appbuild

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildPreservesPreviousOnFailure(t *testing.T) {
	for _, mode := range []string{"fail", "missing", "cancel", "success"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			config := filepath.Join(dir, "omnigo.json")
			target := filepath.Join(dir, "app")
			os.WriteFile(config, []byte(`{"package":".","output":"app","goos":"darwin","goarch":"arm64","before":[["frontend","build"]]}`), 0600)
			os.WriteFile(target, []byte("old"), 0700)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			calls := 0
			run := func(_ context.Context, wd string, args, env []string, _ io.Writer) error {
				calls++
				if wd != dir {
					t.Fatal(wd)
				}
				if calls == 1 {
					if args[0] != "frontend" {
						t.Fatal(args)
					}
					return nil
				}
				if !strings.Contains(strings.Join(env, "\n"), "CGO_ENABLED=0") {
					t.Fatal(env)
				}
				if mode == "fail" {
					return errors.New("compiler failed")
				}
				if mode == "missing" {
					return nil
				}
				if mode == "cancel" {
					cancel()
				}
				return os.WriteFile(args[4], []byte("new"), 0700)
			}
			_, err := Build(ctx, config, io.Discard, run)
			if (err == nil) != (mode == "success") {
				t.Fatal(err)
			}
			got, _ := os.ReadFile(target)
			want := "old"
			if mode == "success" {
				want = "new"
			}
			if string(got) != want {
				t.Fatal(string(got))
			}
			leftovers, _ := filepath.Glob(filepath.Join(dir, ".omni-build-*"))
			if len(leftovers) != 0 {
				t.Fatal(leftovers)
			}
		})
	}
}
func TestBuildRejectsInvalidConfigurationBeforeExecution(t *testing.T) {
	for _, raw := range []string{`null`, `{"package":".","output":"app","goos":"linux","goarch":"arm64","typo":true}`, `{} {}`, `{"package":".","output":".","goos":"linux","goarch":"arm64"}`} {
		p := filepath.Join(t.TempDir(), "omnigo.json")
		os.WriteFile(p, []byte(raw), 0600)
		_, err := Build(context.Background(), p, io.Discard, func(context.Context, string, []string, []string, io.Writer) error {
			t.Fatal("executed invalid config")
			return nil
		})
		if err == nil {
			t.Fatal(raw)
		}
	}
}

func TestWebViewTargetTags(t *testing.T) {
	for _, tc := range []struct{ os, flag, tag string }{
		{"windows", "true", "omnigo_webview2"}, {"linux", "true", "omnigo_webkitgtk"},
		{"windows", "false", ""}, {"linux", "false", ""}, {"darwin", "true", ""},
	} {
		dir := t.TempDir()
		config := filepath.Join(dir, "omnigo.json")
		data := `{"package":".","output":"out","goos":"` + tc.os + `","goarch":"arm64","webview":` + tc.flag + `}`
		if err := os.WriteFile(config, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		_, err := Build(t.Context(), config, io.Discard, func(_ context.Context, _ string, argv, env []string, _ io.Writer) error {
			args := strings.Join(argv, " ")
			if (tc.tag == "" && strings.Contains(args, "-tags")) || (tc.tag != "" && !strings.Contains(args, "-tags "+tc.tag+" ")) {
				t.Fatal(tc, args)
			}
			return os.WriteFile(argv[4], []byte("app"), 0700)
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestDesktopBuildProfiles(t *testing.T) {
	for _, tc := range []struct {
		settings, want string
		invalid        bool
	}{
		{"", "", false},
		{`,"strip":true`, "-ldflags -s -w ", false},
		{`,"goOnly":true`, "-tags omnigo_goonly ", false},
		{`,"goOnly":true,"strip":true,"toolchain":"go"`, "-ldflags -s -w -tags omnigo_goonly ", false},
		{`,"goOnly":true,"webview":true`, "", true},
		{`,"goOnly":true,"toolchain":"web"`, "", true},
		{`,"goOnly":true,"toolchain":"studio"`, "", true},
	} {
		config := filepath.Join(t.TempDir(), "omnigo.json")
		data := `{"package":".","output":"out","goos":"darwin","goarch":"arm64","before":[["prepare"]]` + tc.settings + "}"
		if err := os.WriteFile(config, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		calls := 0
		_, err := Build(t.Context(), config, io.Discard, func(_ context.Context, _ string, argv, env []string, _ io.Writer) error {
			calls++
			if tc.invalid {
				t.Fatalf("ran %q before validating %s", argv, data)
			}
			if argv[0] == "prepare" {
				return nil
			}
			if got := strings.Join(argv[5:], " "); got != tc.want+"." {
				t.Errorf("%s: got %q", data, got)
			}
			if strings.Contains(tc.settings, `"strip":true`) && argv[6] != "-s -w" {
				t.Errorf("ldflags must be a single argument: %q", argv)
			}
			return os.WriteFile(argv[4], []byte("app"), 0700)
		})
		if (err != nil) != tc.invalid || (!tc.invalid && calls != 2) {
			t.Fatalf("%s: calls=%d err=%v", data, calls, err)
		}
	}
}
