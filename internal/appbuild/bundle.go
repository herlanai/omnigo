package appbuild

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// FileAssociation declares a group of filename extensions without a leading dot.
type FileAssociation struct {
	Ext       []string `json:"ext"`
	Name      string   `json:"name,omitempty"`
	MimeType  string   `json:"mimeType,omitempty"`
	Role      string   `json:"role,omitempty"`
	Platforms []string `json:"platforms,omitempty"` // Empty applies to all desktop targets.
}

var associationPlatforms = []string{"darwin", "windows", "linux"}

// Filter only after validating all declarations. Keep the original list
// available when packaging the same configuration for another target.
func (b BundleConfig) forPlatform(goos string) *BundleConfig {
	all := b.FileAssociations
	b.FileAssociations = nil
	for _, a := range all {
		if len(a.Platforms) == 0 || slices.Contains(a.Platforms, goos) {
			b.FileAssociations = append(b.FileAssociations, a)
		}
	}
	return &b
}

type bundleResource struct {
	name   string // slash-separated path relative to the configuration directory
	source string
}

var (
	schemePattern    = regexp.MustCompile(`^[a-z][a-z0-9+.\-]*$`)
	extensionPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9+_-]*$`)
	mimePattern      = regexp.MustCompile(`^[a-z0-9][a-z0-9+._-]*/[a-z0-9][a-z0-9+._-]*$`)
)

// Check declarations before running any build hooks. Resolve generated resource
// files separately after the build, before starting a platform packager.
func (b *BundleConfig) validateDeclarations(dir, output string) error {
	schemes := make(map[string]bool)
	for i, raw := range b.URLSchemes {
		s := strings.ToLower(raw)
		if !schemePattern.MatchString(s) || schemes[s] {
			return fmt.Errorf("appbuild: invalid or duplicate bundle.urlSchemes entry %q", raw)
		}
		b.URLSchemes[i], schemes[s] = s, true
	}
	type associationKey struct{ platform, ext string }
	exts := make(map[associationKey]bool)
	for i := range b.FileAssociations {
		a := &b.FileAssociations[i]
		for j, platform := range a.Platforms {
			if !slices.Contains(associationPlatforms, platform) || slices.Contains(a.Platforms[:j], platform) {
				return fmt.Errorf("appbuild: invalid or duplicate bundle.fileAssociations[%d] platform %q", i, platform)
			}
		}
		platforms := a.Platforms
		if len(platforms) == 0 {
			platforms = associationPlatforms
		}
		if len(a.Ext) == 0 {
			return fmt.Errorf("appbuild: bundle.fileAssociations[%d] requires ext", i)
		}
		for j, raw := range a.Ext {
			ext := strings.ToLower(raw)
			if !extensionPattern.MatchString(ext) {
				return fmt.Errorf("appbuild: invalid file extension %q", raw)
			}
			for _, platform := range platforms {
				key := associationKey{platform, ext}
				if exts[key] {
					return fmt.Errorf("appbuild: duplicate file extension %q for %s", raw, platform)
				}
				exts[key] = true
			}
			a.Ext[j] = ext
		}
		if a.Name == "" {
			a.Name = strings.ToUpper(a.Ext[0]) + " Document"
		}
		if strings.TrimSpace(a.Name) == "" || strings.ContainsFunc(a.Name, unicode.IsControl) {
			return fmt.Errorf("appbuild: invalid file association name %q", a.Name)
		}
		if a.Role == "" {
			a.Role = "Editor"
		}
		if a.Role != "Editor" && a.Role != "Viewer" {
			return fmt.Errorf("appbuild: invalid file association role %q", a.Role)
		}
		a.MimeType = strings.ToLower(a.MimeType)
		if a.MimeType != "" && !mimePattern.MatchString(a.MimeType) {
			return fmt.Errorf("appbuild: invalid file association mimeType %q", a.MimeType)
		}
	}
	for i, raw := range b.Resources {
		name := strings.TrimSuffix(strings.TrimPrefix(filepath.ToSlash(raw), "./"), "/")
		if !validResourceName(name) {
			return fmt.Errorf("appbuild: invalid bundle.resources path %q", raw)
		}
		// Never collect a staging directory, previous releases, or the binary.
		path := strings.ToLower(resolve(dir, filepath.FromSlash(name)))
		for _, target := range []string{b.Destination, output} {
			rel, err := filepath.Rel(path, strings.ToLower(resolve(dir, target)))
			if err == nil && filepath.IsLocal(rel) {
				return fmt.Errorf("appbuild: bundle.resources path %q contains build output %q", raw, target)
			}
		}
		b.Resources[i] = name
	}
	return nil
}

func validResourceName(name string) bool {
	return name != "." && fs.ValidPath(name) && !strings.ContainsAny(name, "\\:") && !strings.ContainsFunc(name, unicode.IsControl)
}

func (b *BundleConfig) collectResources(ctx context.Context, dir string) error {
	b.resourceFiles = nil
	seen := make(map[string]bool)
	for _, name := range b.Resources {
		// WalkDir does not follow symlinks inside a tree. Check ancestors
		// separately when the user explicitly lists a nested path.
		parent := dir
		parts := strings.Split(name, "/")
		for _, part := range parts[:len(parts)-1] {
			parent = filepath.Join(parent, part)
			info, err := os.Lstat(parent)
			if err != nil {
				return err
			}
			if !info.IsDir() {
				return fmt.Errorf("appbuild: resource parent must be a directory, not a link or file: %s", parent)
			}
		}
		err := filepath.WalkDir(filepath.Join(dir, filepath.FromSlash(name)), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			rel, err := filepath.Rel(dir, path)
			if err != nil {
				return err
			}
			rel = filepath.ToSlash(rel)
			key := strings.ToLower(rel)
			root, _, _ := strings.Cut(key, "/")
			if !validResourceName(rel) || seen[key] || root == "appicon.icns" || root == "licenses" {
				return fmt.Errorf("appbuild: invalid, reserved or duplicate resource %q", rel)
			}
			seen[key] = true
			if d.IsDir() {
				return nil
			}
			if !d.Type().IsRegular() {
				return fmt.Errorf("appbuild: resource must be a regular file: %s", path)
			}
			b.resourceFiles = append(b.resourceFiles, bundleResource{name: rel, source: path})
			return nil
		})
		if err != nil {
			return err
		}
	}
	return nil
}
