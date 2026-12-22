package mobilebuild

import (
	"archive/zip"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestAndroidSecondaryDex(t *testing.T) {
	dir := t.TempDir()
	makeZip := func(name string, files map[string]string) string {
		t.Helper()
		path := filepath.Join(dir, name)
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		w := zip.NewWriter(f)
		for name, data := range files {
			z, err := w.Create(name)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = io.WriteString(z, data); err != nil {
				t.Fatal(err)
			}
		}
		if err = w.Close(); err != nil {
			t.Fatal(err)
		}
		if err = f.Close(); err != nil {
			t.Fatal(err)
		}
		return path
	}
	native := makeZip("native", map[string]string{"classes.dex": "host", "lib/arm64-v8a/libapp.so": "go", "META-INF/OLD.SF": "invalid", "AndroidManifest.xml": "old"})
	res := makeZip("res", map[string]string{"AndroidManifest.xml": "modern"})
	out := filepath.Join(dir, "app.apk")
	if err := mergeAPK(native, res, out, []byte("bridge")); err != nil {
		t.Fatal(err)
	}
	r, err := zip.OpenReader(out)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	want := map[string]string{"classes.dex": "host", "classes2.dex": "bridge", "AndroidManifest.xml": "modern", "lib/arm64-v8a/libapp.so": "go"}
	for _, f := range r.File {
		stream, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(stream)
		stream.Close()
		if err != nil || want[f.Name] != string(data) {
			t.Fatalf("wrong APK entry %s: %v", f.Name, err)
		}
		delete(want, f.Name)
	}
	if len(want) > 0 {
		t.Fatal("lost files", want)
	}
	other := makeZip("other", map[string]string{"classes2.dex": "collision"})
	if err := mergeAPK(other, res, filepath.Join(dir, "collision"), []byte("new")); err == nil {
		t.Fatal("silently replaced existing DEX")
	}
}
