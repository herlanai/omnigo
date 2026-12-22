//go:build !ios && !android

package host

import (
	"errors"
	"path/filepath"
	"slices"
	"testing"

	"github.com/herlanai/omnigo/omniwindow"
)

func TestZenityOptionsAndDismissal(t *testing.T) {
	r := dialogRequest{message: &omniwindow.MessageDialogOptions{
		Kind: "question", Message: "<a>?", Detail: "--extra-button=x",
		Buttons: []string{"Proceed", "Stop"}, CancelButton: 1,
	}}
	args, err := zenityOptions(r)
	if err != nil || !slices.Equal(args, []string{"--question", "--no-markup", "--title=", "--text=<a>?\n\n--extra-button=x", "--ok-label=Proceed", "--cancel-label=Stop"}) {
		t.Fatal(args, err)
	}
	for _, cancel := range []bool{false, true} {
		out := zenityResult(r, nil, cancel)
		if out.err != nil || (out.message.Response == 1) != cancel {
			t.Fatal(out)
		}
	}
	r.message.CancelButton = 0
	if _, err := zenityOptions(r); !errors.Is(err, ErrUnsupported) {
		t.Fatal(err)
	}
}

func TestZenitySelection(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a b.txt")
	r := dialogRequest{save: true, file: omniwindow.FileDialogOptions{DefaultPath: path, Filters: []omniwindow.FileFilter{{Name: "Source", Extensions: []string{"txt", "md"}}}}}
	args, err := zenityOptions(r)
	if err != nil || !slices.Equal(args, []string{"--file-selection", "--title=", "--save", "--confirm-overwrite", "--filename=" + path, "--file-filter=Source | *.txt *.md"}) {
		t.Fatal(args, err)
	}
	if out := zenityResult(r, []byte(path+"\n"), false); out.err != nil || !slices.Equal(out.file.Paths, []string{path}) {
		t.Fatal(out)
	}
	if out := zenityResult(r, nil, true); out.err != nil || !out.file.Canceled || len(out.file.Paths) != 0 {
		t.Fatal(out)
	}
	if out := zenityResult(r, []byte("invalid\n"), false); out.err == nil {
		t.Fatal(out)
	}
	t.Setenv("PATH", t.TempDir())
	if out := runZenity(t.Context(), r); !errors.Is(out.err, ErrUnsupported) {
		t.Fatal(out)
	}
	r.save = false
	r.file.Multiple = true
	if _, err := zenityOptions(r); !errors.Is(err, ErrUnsupported) {
		t.Fatal(err)
	}
}
