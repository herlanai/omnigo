package appbuild

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestPackageSigning(t *testing.T) {
	sign := "Developer ID Application: Example (TEAM)"
	for _, opt := range []PackageOptions{{Sign: "-"}, {NotaryProfile: "profile"}, {WindowsCert: "1234"}, {Sign: sign, NotaryProfile: "--bad"}} {
		if opt.validate("darwin") == nil {
			t.Fatal(opt)
		}
	}
	if (PackageOptions{Sign: sign}).validate("linux") == nil {
		t.Fatal("accepted incompatible signer")
	}
	for _, tc := range []struct {
		opts  PackageOptions
		steps []string
	}{
		{PackageOptions{}, []string{"codesign --force --sign - Demo.app", "codesign --verify --strict Demo.app"}},
		{PackageOptions{Sign: sign, NotaryProfile: "demo"}, []string{"codesign --force --sign " + sign + " --timestamp --options runtime Demo.app", "codesign --verify --strict Demo.app", "ditto -c -k --keepParent Demo.app Demo.zip", "xcrun notarytool submit Demo.zip --keychain-profile demo --wait", "xcrun stapler staple Demo.app", "xcrun stapler validate Demo.app", "codesign --verify --strict Demo.app"}},
	} {
		for fail := 0; fail <= len(tc.steps); fail++ {
			calls := 0
			err := signMacArtifact(func(args ...string) error {
				if calls >= len(tc.steps) || strings.Join(args, " ") != tc.steps[calls] {
					t.Fatal(calls, args)
				}
				calls++
				if calls == fail {
					return errors.New("failure")
				}
				return nil
			}, tc.opts, "Demo.app", "Demo.zip")
			if fail > 0 && (err == nil || calls != fail) || fail == 0 && (err != nil || calls != len(tc.steps)) {
				t.Fatal(fail, calls, err)
			}
		}
	}
}

func TestDebArchives(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.deb")
	if err := writeDeb(t.Context(), path, "Package: demo\n", []debEntry{{name: "usr/bin/demo", text: "data", mode: 0755}}); err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(path)
	if err != nil || !bytes.HasPrefix(body, []byte("!<arch>\n")) {
		t.Fatal(err)
	}
	body = body[8:]
	for i, name := range []string{"debian-binary", "control.tar.gz", "data.tar.gz"} {
		if len(body) < 60 || strings.TrimSpace(string(body[:16])) != name || string(body[58:60]) != "\x60\n" {
			t.Fatal(name)
		}
		size, err := strconv.Atoi(strings.TrimSpace(string(body[48:58])))
		if err != nil || len(body) < 60+size {
			t.Fatal(size, err)
		}
		data := body[60 : 60+size]
		body = body[60+size+size%2:]
		if i == 0 {
			if string(data) != "2.0\n" {
				t.Fatal(string(data))
			}
			continue
		}
		gz, err := gzip.NewReader(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		tr := tar.NewReader(gz)
		h, err := tr.Next()
		if err != nil {
			t.Fatal(err)
		}
		got, err := io.ReadAll(tr)
		if err != nil {
			t.Fatal(err)
		}
		if i == 1 && (h.Name != "./control" || string(got) != "Package: demo\n") || i == 2 && (h.Name != "./usr/bin/demo" || h.Mode != 0755 || string(got) != "data") {
			t.Fatal(h, string(got))
		}
		gz.Close()
	}
	if len(body) != 0 {
		t.Fatal(len(body))
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := writeDeb(ctx, path+".cancel", "", nil); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestNSIS(t *testing.T) {
	b := &BundleConfig{ID: "com.example.test", Name: `Tester "中文"`, Version: "1.2.3", Licenses: []string{"LICENSE"}}
	for _, name := range []string{"*.txt", "test\".txt", "a\n!error", "$var", "LICENSE", "COM9.txt", "nul"} {
		cfg := *b
		cfg.Licenses = append(cfg.Licenses, name)
		if _, err := installerScript(&cfg, true); err == nil {
			t.Fatal(name)
		}
	}
	script, err := installerScript(b, true)
	if err != nil || strings.Contains(script, "RMDir /r") || !strings.Contains(script, "RequestExecutionLevel user") {
		t.Fatal(err)
	}
	tool, err := exec.LookPath("makensis")
	if err != nil {
		t.Log("NSIS compiler not installed")
		return
	}
	dir := t.TempDir()
	for file, body := range map[string]string{"setup.nsi": script, "app.exe": "test", "license0": "test", "WebView2Loader.dll": "test"} {
		if err = os.WriteFile(filepath.Join(dir, file), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.CommandContext(t.Context(), tool, "setup.nsi")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if info, err := os.Stat(filepath.Join(dir, "bundle.exe")); err != nil || info.Size() == 0 {
		t.Fatal(err)
	}
}

func TestReleaseRequiresUniqueSigningIdentity(t *testing.T) {
	const id = "Developer ID Application: My Company (TEAM)"
	const good = "  1) 1234567890 \"" + id + "\"\n"
	for _, bad := range []string{"", "  0 valid identities found\n", strings.Replace(good, "Developer ID Application", "Apple Development", 1), strings.Replace(good, "My Company", "My Company 2", 1), good + good} {
		if err := matchDeveloperID([]byte(bad), id); err == nil || strings.Contains(err.Error(), "My Company") {
			t.Fatal("accepted missing, ambiguous or disclosed identity")
		}
	}
	if err := matchDeveloperID([]byte(good+"  1 valid identities found\n"), id); err != nil {
		t.Fatal(err)
	}
}

func TestPackageValidationAndPublication(t *testing.T) {
	dir := t.TempDir()
	for name, content := range map[string]string{"go.mod": "module example.com/probe\ngo 1.26\n", "main.go": "package main\nfunc main() {}", "LICENSE": "probe"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("GOWORK", "off")
	dest := filepath.Join(dir, "release")
	cfg := Config{Package: "main.go", Output: "bin/probe", GOOS: "linux", GOARCH: "amd64", Bundle: &BundleConfig{Name: "Probe", ID: "com.example.probe", Version: "1.0", Licenses: []string{"LICENSE"}, Destination: dest}}
	for _, fail := range []string{"verify", "report", ""} {
		stop := errors.New("intentional failure")
		var calls []string
		opts := PackageOptions{
			VerifyBinary: func(bin string) error {
				calls = append(calls, "verify")
				if _, err := os.Stat(bin); err != nil {
					return err
				}
				if fail == "verify" {
					return stop
				}
				return nil
			},
			BeforePublish: func(release string) error {
				calls = append(calls, "report")
				if _, err := os.Stat(filepath.Join(release, "com.example.probe_1.0_amd64.deb")); err != nil {
					return err
				}
				if fail == "report" {
					return stop
				}
				return os.WriteFile(filepath.Join(release, "report"), []byte("ok"), 0600)
			},
		}
		_, err := packageProject(t.Context(), dir, cfg, opts, io.Discard)
		want := "verify,report"
		if fail == "verify" {
			want = "verify"
		}
		if strings.Join(calls, ",") != want {
			t.Fatal(calls, err)
		}
		if fail != "" {
			if !errors.Is(err, stop) {
				t.Fatal(fail, err)
			}
			if _, err := os.Stat(dest); !os.IsNotExist(err) {
				t.Fatal("published on failure", fail)
			}
		} else if data, e := os.ReadFile(filepath.Join(dest, "report")); err != nil || e != nil || string(data) != "ok" {
			t.Fatal(err, e)
		}
	}
}
