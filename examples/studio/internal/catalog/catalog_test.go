package catalog

import (
	"encoding/json"
	"github.com/herlanai/omnigo/examples/studio/games"
	"github.com/herlanai/omnigo/examples/studio/internal/demos"
	"os"
	"testing"
)

func TestCatalogTracksEveryReferenceEntryAndPlugin(t *testing.T) {
	entries := Entries()
	seen := map[string]Entry{}
	for _, e := range entries {
		if _, ok := seen[e.ID]; ok {
			t.Fatalf("duplicate %s", e.ID)
		}
		seen[e.ID] = e
		if e.Demo != "" && e.Demo != "plugin/chromium" && e.Demo != "web-view" && !demos.Supported(e.Demo) {
			t.Fatalf("invalid demo %s", e.ID)
		}
	}
	var ref struct {
		Catalog []struct {
			ID string `json:"id"`
		} `json:"catalog"`
	}
	read(t, "../../../../docs/compatibility/controls/reference.json", &ref)
	var status struct {
		Controls []Entry `json:"controls"`
	}
	read(t, "../../../../docs/compatibility/controls/status.json", &status)
	for _, e := range ref.Catalog {
		if _, ok := seen[e.ID]; !ok {
			t.Errorf("missing control %s", e.ID)
		}
	}
	for _, e := range status.Controls {
		if seen[e.ID].Status != e.Status {
			t.Errorf("stale status %s; run pnpm studio:catalog", e.ID)
		}
		if e.Status == "partial" && seen[e.ID].Demo == "" {
			t.Errorf("partial control has no executable demo: %s", e.ID)
		}
	}
	var baseline struct {
		Plugins []string `json:"plugins"`
	}
	read(t, "../../../../docs/compatibility/reference.json", &baseline)
	for _, id := range baseline.Plugins {
		if _, ok := seen["plugin/"+id]; !ok {
			t.Errorf("missing plugin %s", id)
		}
	}
}
func read(t *testing.T, path string, v any) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, v); err != nil {
		t.Fatal(err)
	}
}

func TestPluginsNeverBorrowSameNamedControlDemo(t *testing.T) {
	for _, e := range Entries() {
		if e.Kind == "plugin" && e.ID != "plugin/loading" && e.Demo != "" && e.Demo != e.ID {
			t.Errorf("unimplemented plugin %s borrows %s", e.ID, e.Demo)
		}
		if e.ID == "terminal" && e.Demo != "terminal" {
			t.Fatal("missing Forma Terminal demo")
		}
	}
}

func TestAdvancedControlsRetainTheirOwnAudit(t *testing.T) {
	var audit struct {
		Controls []Entry `json:"controls"`
	}
	read(t, "../../../../docs/compatibility/controls/advanced.json", &audit)
	entries := map[string]Entry{}
	for _, entry := range Entries() {
		entries[entry.ID] = entry
	}
	for _, control := range audit.Controls {
		entry, ok := entries[control.ID]
		if !ok || entry.Status != control.Status {
			t.Errorf("missing or stale advanced control %s", control.ID)
		}
		if control.Status == "pending" && entry.Demo != "" {
			t.Errorf("pending control borrows a demo: %s", control.ID)
		}
	}
}

func TestGameCategoryLaunches(t *testing.T) {
	count := 0
	for _, e := range Entries() {
		if e.Group != "games" {
			continue
		}
		if e.Genre == "" || e.Title == "" || e.Demo != e.ID || !HasDemo(e.ID) {
			t.Fatal(e)
		}
		count++
	}
	if count != len(games.Library)+2 {
		t.Fatalf("game entries: %d", count)
	}
}

func TestGameControlLaunchers(t *testing.T) {
	byID := map[string]Entry{}
	for _, entry := range Entries() {
		if entry.Group == "game-controls" {
			byID[entry.ID] = entry
		}
	}
	if len(byID) != len(games.Controls) {
		t.Fatal("outdated control catalog")
	}
	for _, c := range games.Controls {
		e := byID[c.ID]
		if e.Demo != c.ID || e.Title != c.Title || e.Symbol == nil || *e.Symbol != c.Symbol || !HasDemo(c.ID) || e.Implementation == nil || *e.Implementation != "omniui/plugins/game/"+c.Path {
			t.Fatal(c.ID, e)
		}
		if _, err := os.Stat("../../../../" + *e.Implementation); err != nil {
			t.Fatal(err)
		}
	}
}
