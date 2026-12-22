// Package scaffold creates standalone Go, WebView and browser projects.
package scaffold

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/herlanai/omnigo/omniweb/client"
	"golang.org/x/mod/modfile"
	modmodule "golang.org/x/mod/module"
	"golang.org/x/mod/semver"
)

//go:embed all:template
var templates embed.FS

func validateModule(name string) error {
	if err := modmodule.CheckImportPath(name); err != nil {
		return fmt.Errorf("scaffold: invalid module path: %w", err)
	}
	if name == "go" || name == "toolchain" {
		return errors.New("scaffold: module path is reserved for the Go toolchain")
	}
	if _, _, ok := modmodule.SplitPathVersion(name); !ok {
		return errors.New("scaffold: invalid module major-version suffix")
	}
	return nil
}

// Create preserves the original browser scaffold for existing internal callers.
func Create(destination, module, framework string) error {
	return CreateProject(destination, module, framework, "browser", "My App", "com.example.myapp")
}

func CreateProject(destination, module, framework, kind, name, bundleID string) error {
	return CreateProjectAt(destination, module, framework, "", kind, name, bundleID)
}

const frameworkModule = "github.com/herlanai/omnigo"

// frameworkRequirement validates the source before creating a destination.
// A version pin describes the Go dependency only. We never fetch modules at init.
func frameworkRequirement(framework, version string) (string, error) {
	if (framework == "") == (version == "") {
		return "", errors.New("scaffold: choose exactly one of --framework and --framework-version")
	}
	if version != "" {
		if semver.Canonical(version) != version || modmodule.Check(frameworkModule, version) != nil {
			return "", errors.New("scaffold: --framework-version requires an exact canonical OmniGo version (v0.x.y or v1.x.y)")
		}
		return "require " + frameworkModule + " " + version + "\n", nil
	}
	path, err := filepath.Abs(framework)
	if err != nil {
		return "", err
	}
	file := filepath.Join(path, "go.mod")
	mod, err := os.ReadFile(file)
	if err != nil {
		return "", err
	}
	parsed, err := modfile.Parse(file, mod, nil)
	if err != nil {
		return "", fmt.Errorf("scaffold: invalid framework go.mod: %w", err)
	}
	if parsed.Module == nil || parsed.Module.Mod.Path != frameworkModule {
		return "", errors.New("scaffold: framework is not an OmniGo checkout")
	}
	return fmt.Sprintf("require %s v0.0.0\n\nreplace %s => %s\n", frameworkModule, frameworkModule, strconv.Quote(filepath.ToSlash(path))), nil
}

func CreateProjectAt(destination, module, framework, version, kind, name, bundleID string) (result error) {
	if kind != "go" && kind != "webview" && kind != "browser" && kind != "mobile" {
		return errors.New("scaffold: template must be go, webview, browser or mobile")
	}
	if err := validateIdentity(name, bundleID); err != nil {
		return err
	}
	if err := validateModule(module); err != nil {
		return err
	}
	requirement, err := frameworkRequirement(framework, version)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(destination, 0755); err != nil {
		return fmt.Errorf("scaffold: destination must be an empty directory: %w", err)
	}
	root, err := os.OpenRoot(destination)
	if err != nil {
		return err
	}
	defer root.Close()
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return err
	}
	if len(entries) != 0 {
		return errors.New("scaffold: destination must be empty")
	}
	// Serialize cooperating initializers after the emptiness check. All writes
	// are exclusive so another writer cannot have a file silently replaced.
	const lock = ".omnigo-init.lock"
	if err := root.Mkdir(lock, 0700); err != nil {
		return fmt.Errorf("scaffold: initialization already in progress: %w", err)
	}
	defer func() {
		if err := root.Remove(lock); err != nil {
			result = errors.Join(result, fmt.Errorf("scaffold: project retained at %s; removing initialization lock: %w", destination, err))
		}
	}()
	write := func(name string, data []byte) error {
		local := filepath.FromSlash(name)
		if err := root.MkdirAll(filepath.Dir(local), 0755); err != nil {
			return err
		}
		file, err := root.OpenFile(local, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
		if err != nil {
			return err
		}
		_, writeErr := file.Write(data)
		return errors.Join(writeErr, file.Close())
	}

	if kind == "browser" {
		err = fs.WalkDir(templates, "template", func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || path == "template/.gitignore" {
				return nil
			}
			data, err := templates.ReadFile(path)
			if err != nil {
				return err
			}
			name := strings.TrimSuffix(strings.TrimPrefix(path, "template/"), ".tmpl")
			return write(name, data)
		})
		if err != nil {
			return fmt.Errorf("scaffold: partial project retained at %s: %w", destination, err)
		}
		if err := write("ui/src/lib/omniweb.ts", []byte(client.TypeScript)); err != nil {
			return fmt.Errorf("scaffold: partial project retained at %s: %w", destination, err)
		}
	} else if kind == "mobile" {
		if err := writeMobile(write, name, bundleID); err != nil {
			return err
		}
	} else {
		if err := writeDesktop(write, kind, name); err != nil {
			return fmt.Errorf("scaffold: partial project retained at %s: %w", destination, err)
		}
	}
	if err := writeConfig(write, kind, name, bundleID); err != nil {
		return err
	}
	if err := write(".gitignore", []byte("/.omni/\n/build/\n/releases/\n/node_modules/\n/ui/node_modules/\n/ui/dist/\n/ui/.tanstack/\n/ui/.output/\n")); err != nil {
		return err
	}
	if err := write("go.mod", []byte("module "+module+"\n\ngo 1.26.6\n\n"+requirement)); err != nil {
		return fmt.Errorf("scaffold: partial project retained at %s: %w", destination, err)
	}
	// A local replace does not inherit go.sum. Reuse the checkout's verified
	// hashes so tidy can work from a populated module cache while offline.
	// Tidy prunes unused entries. Never seed a remote version with local sums.
	if framework != "" {
		source, err := os.OpenRoot(framework)
		if err != nil {
			return err
		}
		defer source.Close()
		sums, err := source.ReadFile("go.sum")
		if err == nil {
			return write("go.sum", sums)
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}
