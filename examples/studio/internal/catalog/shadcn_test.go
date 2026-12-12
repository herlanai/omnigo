package catalog

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"testing"
)

// The shadcn inventory and Studio must resolve the same public Go symbols.
// Demo execution is checked separately by the interaction sweep.
func TestShadcnInventory(t *testing.T) {
	const root = "../../../.."
	var inventory struct {
		Controls []struct{ ID, Symbol, Implementation string }
	}
	read(t, filepath.Join(root, "docs/compatibility/controls/shadcn.json"), &inventory)
	if len(inventory.Controls) != 66 {
		t.Fatal("review upstream inventory change", len(inventory.Controls))
	}
	entries := map[string]Entry{}
	for _, e := range Entries() {
		entries[e.ID] = e
	}
	seen := map[string]bool{}
	for _, c := range inventory.Controls {
		e := entries[c.ID]
		if seen[c.ID] || e.Demo != c.ID || e.Symbol == nil || *e.Symbol != c.Symbol || e.Implementation == nil || *e.Implementation != c.Implementation {
			t.Errorf("inconsistent entry %s", c.ID)
		}
		seen[c.ID] = true
		file, err := parser.ParseFile(token.NewFileSet(), filepath.Join(root, c.Implementation), nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, decl := range file.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv == nil && fn.Name.IsExported() && fn.Name.Name == c.Symbol {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("no exported %s in %s", c.Symbol, c.Implementation)
		}
	}
}
