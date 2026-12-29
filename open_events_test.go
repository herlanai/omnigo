package omnigo

import (
	"context"
	"testing"

	"github.com/herlanai/omnigo/omniwindow/host"
)

func TestApplicationForwardsOpenEvents(t *testing.T) {
	var file, link string
	var files []string
	app, err := New(Options{
		InitialWindow: "document",
		CreateWindow: func(string, bool, host.WindowServices) (host.ContentWindowOptions, error) {
			return host.ContentWindowOptions{}, nil
		},
		OnOpenFiles: func(paths []string) { files = paths },
		OnOpenFile:  func(path string) { file = path },
		OnOpenURL:   func(raw string) { link = raw },
	})
	if err != nil {
		t.Fatal(err)
	}
	err = app.run(t.Context(), func(_ context.Context, options host.Options) error {
		options.OnOpenFiles([]string{"/tmp/read me.md", "/tmp/第二份.md"})
		options.OnOpenFile("/tmp/read me.md")
		options.OnOpenURL("notes://open?id=one%20two")
		return nil
	})
	if err != nil || file != "/tmp/read me.md" || link != "notes://open?id=one%20two" || len(files) != 2 || files[0] != file || files[1] != "/tmp/第二份.md" {
		t.Fatal(err, files, file, link)
	}
}
