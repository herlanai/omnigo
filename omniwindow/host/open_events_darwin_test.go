//go:build darwin && (amd64 || arm64)

package host

import (
	"slices"
	"testing"
)

func TestOpenEventBoundaries(t *testing.T) {
	const one, two, url = "/tmp/read me.md", "/tmp/你好", "notes://open?id=one%20two"
	var order []string
	var retained [][]string
	c := DesktopCallbacks{
		OpenFiles: func(paths []string) {
			order = append(order, "batch")
			retained = append(retained, paths)
			paths[0] = "changed"
		},
		OpenFile: func(path string) { order = append(order, path) },
		OpenURL:  func(raw string) { order = append(order, raw) },
	}
	c.dispatchOpen(nil)
	c.dispatchOpen([]openTarget{{value: url}})
	c.dispatchOpen([]openTarget{{one, true}, {url, false}, {two, true}, {one, true}})
	c.dispatchOpen([]openTarget{{two, true}})
	if !slices.Equal(order, []string{url, "batch", one, url, two, one, "batch", two}) || len(retained) != 2 ||
		!slices.Equal(retained[0], []string{"changed", two, one}) || !slices.Equal(retained[1], []string{"changed"}) {
		t.Fatal(order, retained)
	}
	order = nil
	c.OpenFiles = func([]string) { panic("failed batch") }
	c.dispatchOpen([]openTarget{{one, true}, {two, true}})
	if !slices.Equal(order, []string{one, two}) {
		t.Fatal("missing individual deliveries", order)
	}
	order = nil
	c.OpenFiles = func(paths []string) { order = append(order, paths...) }
	c.OpenFile, c.OpenURL = nil, nil
	c.dispatchOpen([]openTarget{{one, true}, {url, false}, {two, true}})
	if !slices.Equal(order, []string{one, two}) {
		t.Fatal("batch only", order)
	}
}
