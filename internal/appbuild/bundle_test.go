package appbuild

import (
	"encoding/xml"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBundleOpenDeclarations(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "omnigo.json")
	if err := os.WriteFile(path, []byte(`{"output":"out/app","bundle":{"id":"org.example.notes","name":"A&B","urlSchemes":["Note+Desk","note-v2"],"fileAssociations":[{"ext":["MD","markdown"],"name":"A < B & C","role":"Viewer","mimeType":"Text/Markdown"},{"ext":["note"]}],"resources":["extras"],"destination":"release"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	_, c, err := loadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	b := c.Bundle
	if err := b.validateDeclarations(dir, c.Output); err != nil {
		t.Fatal(err)
	}
	got := bundlePlist(b)
	var root struct {
		XMLName xml.Name `xml:"plist"`
	}
	if err := xml.Unmarshal([]byte(got), &root); err != nil {
		t.Fatal(err)
	}
	for _, fragment := range []string{
		"<key>CFBundleURLSchemes</key><array><string>note+desk</string><string>note-v2</string>",
		"<key>CFBundleTypeExtensions</key><array><string>md</string><string>markdown</string>",
		"<key>CFBundleTypeMIMETypes</key><array><string>text/markdown</string>",
		"<key>CFBundleTypeRole</key><string>Viewer</string>",
		"<key>CFBundleTypeName</key><string>A &lt; B &amp; C</string>",
		"<key>CFBundleTypeName</key><string>NOTE Document</string><key>CFBundleTypeRole</key><string>Editor</string>",
	} {
		if !strings.Contains(got, fragment) {
			t.Errorf("missing %q in %s", fragment, got)
		}
	}
	if plain := bundlePlist(&BundleConfig{}); strings.Contains(plain, "CFBundleURLTypes") || strings.Contains(plain, "CFBundleDocumentTypes") {
		t.Fatal("unexpected declarations in plain app")
	}
}

func TestRejectInvalidBundleDeclarations(t *testing.T) {
	dir := t.TempDir()
	for _, b := range []BundleConfig{
		{URLSchemes: []string{"file:"}}, {URLSchemes: []string{"a", "A"}}, {URLSchemes: []string{"1test"}},
		{FileAssociations: []FileAssociation{{}}}, {FileAssociations: []FileAssociation{{Ext: []string{".bad"}}}},
		{FileAssociations: []FileAssociation{{Ext: []string{"txt"}}, {Ext: []string{"TXT"}}}},
		{FileAssociations: []FileAssociation{{Ext: []string{"md"}, Platforms: []string{"macos"}}}},
		{FileAssociations: []FileAssociation{{Ext: []string{"md"}, Platforms: []string{"linux", "linux"}}}},
		{FileAssociations: []FileAssociation{{Ext: []string{"txt"}}, {Ext: []string{"TXT"}, Platforms: []string{"linux"}}}},
		{FileAssociations: []FileAssociation{{Ext: []string{"md"}, Platforms: []string{"linux", "windows"}}, {Ext: []string{"MD"}, Platforms: []string{"darwin", "windows"}}}},
		{FileAssociations: []FileAssociation{{Ext: []string{"md"}, Role: "bad"}}},
		{FileAssociations: []FileAssociation{{Ext: []string{"md"}, Name: "bad\nvalue"}}},
		{FileAssociations: []FileAssociation{{Ext: []string{"md"}, MimeType: "text/markdown;extra"}}},
		{Resources: []string{"."}}, {Resources: []string{"../secret"}}, {Resources: []string{"a/../b"}},
		{Resources: []string{"/etc"}}, {Resources: []string{"C:/tmp"}},
		{Resources: []string{"out"}}, {Resources: []string{"release"}},
	} {
		b.Destination = "release/test"
		if err := b.validateDeclarations(dir, "out/app"); err == nil {
			t.Errorf("accepted invalid configuration %+v", b)
		}
	}
}

func TestCollectBundleResources(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "extras", "资料"), 0755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"extras/资料/a.txt", "extras/z.txt", "b.json", "AppIcon.icns"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(name), 0600); err != nil {
			t.Fatal(err)
		}
	}
	collect := func(names ...string) ([]bundleResource, error) {
		b := &BundleConfig{Resources: names, Destination: "release"}
		if err := b.validateDeclarations(dir, "build/app"); err != nil {
			return nil, err
		}
		err := b.collectResources(t.Context(), dir)
		return b.resourceFiles, err
	}
	got, err := collect("./extras/", "b.json")
	if err != nil || len(got) != 3 {
		t.Fatal(got, err)
	}
	for i, name := range []string{"extras/z.txt", "extras/资料/a.txt", "b.json"} {
		if got[i].name != name || got[i].source != filepath.Join(dir, name) {
			t.Fatalf("resource %d: %+v", i, got[i])
		}
	}
	for _, names := range [][]string{{"extras", "extras/z.txt"}, {"AppIcon.icns"}, {"missing"}} {
		if _, err := collect(names...); err == nil {
			t.Errorf("accepted %v", names)
		}
	}
	if err := os.Symlink(filepath.Join(dir, "extras"), filepath.Join(dir, "link")); err != nil {
		t.Skip(err)
	}
	for _, name := range []string{"link", "link/z.txt"} {
		if _, err := collect(name); err == nil {
			t.Errorf("accepted symlink %s", name)
		}
	}
}

func TestPlatformFileAssociations(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "omnigo.json")
	if err := os.WriteFile(path, []byte(`{"output":"out/app","bundle":{"fileAssociations":[
		{"ext":["TXT"],"name":"All targets"},
		{"ext":["note"],"name":"Mac only","platforms":["darwin"],"role":"Viewer"},
		{"ext":["NOTE"],"name":"Other desktops","platforms":["windows","linux"]},
		{"ext":["log"],"platforms":[]}
	]}}`), 0600); err != nil {
		t.Fatal(err)
	}
	_, c, err := loadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	b := c.Bundle
	if err = b.validateDeclarations(dir, c.Output); err != nil {
		t.Fatal(err)
	}
	for target, want := range map[string]string{"darwin": "Mac only", "windows": "Other desktops", "linux": "Other desktops"} {
		got := b.forPlatform(target).FileAssociations
		if len(got) != 3 || got[0].Ext[0] != "txt" || got[1].Ext[0] != "note" || got[1].Name != want || got[2].Ext[0] != "log" {
			t.Errorf("target %s got %+v", target, got)
		}
	}
	if got := bundlePlist(b.forPlatform("darwin")); !strings.Contains(got, "Mac only") || strings.Contains(got, "Other desktops") {
		t.Error(got)
	}
	if len(b.FileAssociations) != 4 {
		t.Fatal("unfiltered configuration changed")
	}
}
