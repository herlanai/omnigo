package appbuild

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/xml"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func installerTestProject(t *testing.T, target string) (string, Config) {
	t.Helper()
	t.Setenv("GOWORK", "off")
	dir := t.TempDir()
	for name, data := range map[string]string{
		"go.mod":  "module example.com/notes\ngo 1.26\n",
		"main.go": "package main\nfunc main() {}\n",
		"LICENSE": "demo", "assets/中文/notes one.txt": "contents", "assets/root.txt": "file",
	} {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0644); err != nil {
			t.Fatal(err)
		}
	}
	c := Config{Package: "main.go", Output: "bin/app", GOOS: target, GOARCH: "amd64", Bundle: &BundleConfig{
		Name: `Notes "测试"`, ID: "com.example.notes", Version: "1.0", Licenses: []string{"LICENSE"}, Destination: "release",
		URLSchemes: []string{"notes+demo", "notes"},
		FileAssociations: []FileAssociation{
			{Ext: []string{"abc", "abcd"}, Name: `Messages "A" & <B>`},
			{Ext: []string{"txt"}, MimeType: "text/plain"},
			{Ext: []string{"text"}, MimeType: "text/plain"},
			{Ext: []string{"maconly"}, Platforms: []string{"darwin"}},
		},
		Resources: []string{"assets"},
	}}
	return dir, c
}

func TestDebDesktopIntegration(t *testing.T) {
	dir, c := installerTestProject(t, "linux")
	release, err := packageProject(t.Context(), dir, c, PackageOptions{}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(release, "com.example.notes_1.0_amd64.deb"))
	if err != nil {
		t.Fatal(err)
	}
	var data []byte
	for raw = raw[8:]; len(raw) >= 60; {
		size, err := strconv.Atoi(strings.TrimSpace(string(raw[48:58])))
		if err != nil || size < 0 || len(raw) < 60+size {
			t.Fatal("invalid ar member")
		}
		if strings.TrimSpace(string(raw[:16])) == "data.tar.gz" {
			data = raw[60 : 60+size]
			break
		}
		raw = raw[60+size+size%2:]
	}
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	payload := make(map[string]string)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasPrefix(h.Name, "./usr/share/") {
			b, err := io.ReadAll(tr)
			if err != nil || h.Mode != 0644 {
				t.Fatal(h, err)
			}
			payload[h.Name] = string(b)
		}
	}
	if payload["./usr/share/com.example.notes/resources/assets/中文/notes one.txt"] != "contents" || payload["./usr/share/com.example.notes/resources/assets/root.txt"] != "file" {
		t.Fatal(payload)
	}
	desktop := payload["./usr/share/applications/com.example.notes.desktop"]
	if !strings.Contains(desktop, "Exec=/usr/bin/com.example.notes %U\n") || !strings.Contains(desktop, "MimeType=x-scheme-handler/notes+demo;x-scheme-handler/notes;application/x-com.example.notes-abc;text/plain;\n") {
		t.Fatal(desktop)
	}
	definitions := payload["./usr/share/mime/packages/com.example.notes.xml"]
	var tree struct {
		XMLName xml.Name `xml:"http://www.freedesktop.org/standards/shared-mime-info mime-info"`
		Types   []struct {
			Comment string `xml:"comment"`
			Globs   []struct {
				Pattern string `xml:"pattern,attr"`
			} `xml:"glob"`
		} `xml:"mime-type"`
	}
	if err := xml.Unmarshal([]byte(definitions), &tree); err != nil || len(tree.Types) != 2 || len(tree.Types[1].Globs) != 2 || tree.Types[1].Globs[1].Pattern != "*.text" || tree.Types[0].Comment != c.Bundle.FileAssociations[0].Name {
		t.Fatal(definitions, err)
	}
	c.Bundle.URLSchemes = nil
	if args, _, _ := debAssociations(c.Bundle, c.Bundle.ID); args != " %F" {
		t.Fatal(args)
	}
}

func TestNSISDesktopIntegration(t *testing.T) {
	dir, c := installerTestProject(t, "windows")
	b := c.Bundle
	if err := b.validateDeclarations(dir, c.Output); err != nil {
		t.Fatal(err)
	}
	b = b.forPlatform(c.GOOS)
	if err := b.collectResources(t.Context(), dir); err != nil {
		t.Fatal(err)
	}
	script, err := installerScript(b, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"$INSTDIR\resources\assets\中文"`, `Delete "$INSTDIR\resources\assets\中文\notes one.txt"`, `"/oname=notes one.txt"`, `\URLAssociations" "notes+demo"`, `\FileAssociations" ".abc"`, `\OpenWithProgids" "OmniGo.com.example.notes.File.abc"`, `RegOpenKeyExW`, `${ElseIf} $0 == 2`, `ReadRegStr $0 HKCU "Software\Classes\notes" "OmniGoOwner"`, `'"$INSTDIR\app.exe" "%1"'`, `DeleteRegKey /ifempty HKCU "Software\Classes\notes"`} {
		if !strings.Contains(script, want) {
			t.Errorf("missing script instruction %q", want)
		}
	}
	for _, bad := range []string{`RMDir /r`, `WriteRegStr HKCU "Software\Classes\.abc"`, `DeleteRegKey HKCU "Software\Classes`, `UserChoice`, "maconly", dir} {
		if strings.Contains(script, bad) {
			t.Errorf("unwanted script instruction %q", bad)
		}
	}
	if _, err := exec.LookPath("makensis"); err != nil {
		t.Log("NSIS compiler unavailable, validated generated script only")
		return
	}
	var output bytes.Buffer
	release, err := packageProject(t.Context(), dir, c, PackageOptions{}, &output)
	if err != nil {
		t.Fatalf("%v: %s", err, output.String())
	}
	if info, err := os.Stat(filepath.Join(release, "com.example.notes-1.0-windows-amd64-setup.exe")); err != nil || info.Size() == 0 {
		t.Fatal(err)
	}
}

func TestInstallerRejectsUnsafeResourceComponents(t *testing.T) {
	_, c := installerTestProject(t, "windows")
	for _, path := range []string{`a/CON/1`, `a/com¹.txt`, `a/PRN .txt`, `a/../b`, `a/invalid.*`, `abc/${Key}`, `a/abc"`, `a/abc?`, `a/final. `, `bad./x`, `bad\name`, `a:stream`, "abc\n!error"} {
		c.Bundle.resourceFiles = []bundleResource{{name: path}}
		if _, err := installerScript(c.Bundle, false); err == nil {
			t.Errorf("accepted %q", path)
		}
	}
	c.Bundle.resourceFiles = nil
	c.Bundle.FileAssociations[0].Name = `${Key}`
	if _, err := installerScript(c.Bundle, false); err == nil {
		t.Error("accepted NSIS token in association name")
	}
}
