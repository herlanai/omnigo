package architecture_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Compile an ordinary consumer against all baseui element constructors. This
// guards the import boundary and API coverage. Event and drawing tests live
// with the plugin and gallery, separate from these signature checks.
func TestExternalLiquidClass(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	write := func(path, data string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, path), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", fmt.Sprintf(`module example.com/frost
go 1.26.6
require github.com/herlanai/omnigo v0.0.0
replace github.com/herlanai/omnigo => %q
`, filepath.ToSlash(root)))
	sums, err := os.ReadFile(filepath.Join(root, "go.sum"))
	if err != nil {
		t.Fatal(err)
	}
	write("go.sum", string(sums))
	var program strings.Builder
	program.WriteString(`package main
import (
	"time"
	ui "github.com/herlanai/omnigo/omniui/baseui"
	old "github.com/herlanai/omnigo/omniui/baseui/glass"
	lc "github.com/herlanai/omnigo/omniui/plugins/liquidclass"
)
func check[T any](base, plugin T) {}
func must(err error) { if err!=nil { panic(err) } }
func main() {
`)
	files, err := filepath.Glob(filepath.Join(root, "omniui", "baseui", "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	fs := token.NewFileSet()
	count := 0
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fs, path, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Recv != nil || !fn.Name.IsExported() || fn.Type.Results.NumFields() != 1 {
				continue
			}
			ret, ok := fn.Type.Results.List[0].Type.(*ast.StarExpr)
			if !ok {
				continue
			}
			ident, ok := ret.X.(*ast.Ident)
			if !ok || ident.Name != "Element" {
				continue
			}
			count++
			name := fn.Name.Name
			switch name {
			case "ButtonGroup", "DropdownMenu", "Tabs":
				// The plugin takes toolbar items, a trigger, or an optional panel.
				// Exercise these contracts explicitly below.
				continue
			}
			if fn.Type.TypeParams != nil {
				name += "[string]"
			}
			fmt.Fprintf(&program, "check(ui.%s, lc.%s)\n", name, name)
		}
	}
	if count < 154 {
		t.Fatalf("only found %d control constructors", count)
	}
	t.Logf("checking %d baseui constructors", count)
	program.WriteString(`
	s,err:=ui.NewSurface(640,520,lc.Theme(false))
	must(err)
	defer s.Close()
	var notices old.ToasterState
	activated:=false
	button:=lc.Button("launch","Launch",func(){activated=true})
	menu:=lc.DropdownMenu("menu",lc.Button("trigger","Next",nil),&ui.MenuState{},[]ui.MenuItem{{ID:"open",Label:"Open"}})
	group:=lc.ButtonGroup("group","Tools",[]ui.ToolbarItem{{ID:"save",Label:"Save"}},false)
	tabs:=lc.Tabs("tabs","Options","one",[]ui.Option{{ID:"one",Label:"One"}},nil,lc.Text("label","First"))
	must(s.Mount(lc.Column("root",lc.Card("panel",button,menu,group,tabs),lc.Toaster("notices",&notices))))
	must(s.Advance(time.Second))
	if !s.Focus("launch"){panic("lost button")}
	must(s.Key(ui.KeyEvent{Key:"Enter"}))
	if !activated{panic("action not delivered")}
	_,err=s.Render()
	must(err)
}
`)
	write("main.go", program.String())
	cmd := exec.CommandContext(t.Context(), "go", "run", "-mod=mod", ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOWORK=off", "GOPROXY=off")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("external LiquidClass app: %v\n%s", err, out)
	}
}
