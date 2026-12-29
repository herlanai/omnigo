package appbuild

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"unicode"
)

// Signing and network access must be explicit CLI choices, never activated
// by loading a project file. Use keychain references instead of credentials.
type PackageOptions struct {
	Sign          string
	NotaryProfile string
	WindowsCert   string
	// Optional local checks cannot be requested by a project file. VerifyBinary
	// runs on the exact build to be packaged. BeforePublish can add reports to
	// the staged release after packaging and before the atomic rename.
	VerifyBinary  func(binary string) error
	BeforePublish func(release string) error
}

func (o PackageOptions) validate(target string) error {
	if o.Sign != "" || o.NotaryProfile != "" {
		if target != "darwin" || !strings.HasPrefix(o.Sign, "Developer ID Application: ") || strings.TrimSpace(strings.TrimPrefix(o.Sign, "Developer ID Application: ")) == "" || strings.ContainsFunc(o.Sign+o.NotaryProfile, unicode.IsControl) || strings.HasPrefix(o.NotaryProfile, "-") {
			return errors.New("appbuild: --sign and --notary-profile require a macOS target and --sign 'Developer ID Application: …'")
		}
	}
	if o.WindowsCert != "" && (target != "windows" || !regexp.MustCompile("^[a-fA-F0-9]{40}$").MatchString(o.WindowsCert)) {
		return errors.New("appbuild: --windows-cert requires a Windows target and a certificate's 40-digit hexadecimal thumbprint")
	}
	return nil
}

// Package builds exactly the configuration validated here, in a fresh
// release directory on the destination filesystem.
func Package(ctx context.Context, config string, opts PackageOptions, output io.Writer) (string, error) {
	dir, c, err := loadConfig(config)
	if err != nil {
		return "", err
	}
	return packageProject(ctx, dir, c, opts, output)
}

func packageProject(ctx context.Context, dir string, c Config, opts PackageOptions, output io.Writer) (string, error) {
	if err := opts.validate(c.GOOS); err != nil {
		return "", err
	}
	b := c.Bundle
	if b == nil || b.Name == "" || b.Name == "." || b.Name == ".." || strings.TrimSpace(b.Name) != b.Name || strings.ContainsAny(b.Name, "/\\:") || strings.ContainsFunc(b.Name, unicode.IsControl) || b.Destination == "" || len(b.Licenses) == 0 {
		return "", errors.New("appbuild: bundle requires name, destination and license files")
	}
	if !regexp.MustCompile(`^[A-Za-z0-9-]+(\.[A-Za-z0-9-]+)+$`).MatchString(b.ID) || !regexp.MustCompile(`^[0-9]+(\.[0-9]+){0,2}$`).MatchString(b.Version) {
		return "", errors.New("appbuild: invalid bundle id or numeric version")
	}
	if err := b.validateDeclarations(dir, c.Output); err != nil {
		return "", err
	}
	b = b.forPlatform(c.GOOS)
	c.Bundle = b
	destination := resolve(dir, b.Destination)
	if _, err := os.Lstat(destination); err == nil {
		return "", errors.New("appbuild: release destination exists; choose a new destination")
	} else if !os.IsNotExist(err) {
		return "", err
	}
	switch c.GOOS {
	case "darwin":
		if runtime.GOOS != "darwin" {
			return "", errors.New("appbuild: macOS packaging requires a macOS host")
		}
		if opts.Sign != "" {
			if err := checkDeveloperID(ctx, opts); err != nil {
				return "", err
			}
		}
		icon, err := os.Open(resolve(dir, b.Icon))
		if err != nil {
			return "", err
		}
		var header [8]byte
		_, err = io.ReadFull(icon, header[:])
		icon.Close()
		if err != nil || string(header[:4]) != "icns" {
			return "", errors.New("appbuild: icon must be ICNS")
		}
	case "windows", "linux":
		if len(b.ID) > 128 || !regexp.MustCompile(`^[A-Za-z0-9]`).MatchString(b.ID) {
			return "", errors.New("appbuild: installer ID must start with a letter or number and be at most 128 bytes")
		}
	default:
		return "", errors.New("appbuild: package target must be darwin, windows or linux")
	}
	if err := os.MkdirAll(filepath.Dir(destination), 0755); err != nil {
		return "", err
	}
	stage, err := os.MkdirTemp(filepath.Dir(destination), ".omni-package-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(stage)
	release := filepath.Join(stage, "release")
	if err = os.Mkdir(release, 0755); err != nil {
		return "", err
	}
	binary, err := build(ctx, dir, c, output, nil)
	if err != nil {
		return "", err
	}
	if opts.VerifyBinary != nil {
		if err := opts.VerifyBinary(binary); err != nil {
			return "", fmt.Errorf("appbuild: verify binary: %w", err)
		}
	}
	if err := b.collectResources(ctx, dir); err != nil {
		return "", fmt.Errorf("appbuild: collect resources: %w", err)
	}
	switch c.GOOS {
	case "darwin":
		err = packageApplicationMac(ctx, dir, stage, release, binary, c, opts, output)
	case "windows":
		err = packageNSIS(ctx, dir, stage, release, binary, c, opts, output)
	case "linux":
		err = packageDeb(ctx, dir, release, binary, c)
	}
	if err != nil {
		return "", fmt.Errorf("appbuild: packaging %s/%s: %w", c.GOOS, c.GOARCH, err)
	}
	if opts.BeforePublish != nil {
		if err := opts.BeforePublish(release); err != nil {
			return "", fmt.Errorf("appbuild: finalize release: %w", err)
		}
	}
	if err = ctx.Err(); err != nil {
		return "", err
	}
	if _, err = os.Lstat(destination); !os.IsNotExist(err) {
		return "", errors.New("appbuild: release destination appeared during packaging")
	}
	if err = os.Rename(release, destination); err != nil {
		return "", err
	}
	return destination, nil
}

// Check release prerequisites before invoking project hooks, building binaries,
// or contacting the timestamp and notary services. Never print keychain output.
func checkDeveloperID(ctx context.Context, opts PackageOptions) error {
	data, err := exec.CommandContext(ctx, "/usr/bin/security", "find-identity", "-v", "-p", "codesigning").Output()
	if err != nil {
		return fmt.Errorf("appbuild: check signing identities: %w", err)
	}
	if err = matchDeveloperID(data, opts.Sign); err != nil {
		return err
	}
	if opts.NotaryProfile != "" {
		for _, tool := range []string{"notarytool", "stapler"} {
			if err = exec.CommandContext(ctx, "/usr/bin/xcrun", "--find", tool).Run(); err != nil {
				return fmt.Errorf("appbuild: %s unavailable: %w", tool, err)
			}
		}
	}
	return nil
}

func matchDeveloperID(data []byte, identity string) error {
	matches := 0
	for line := range strings.SplitSeq(string(data), "\n") {
		_, name, ok := strings.Cut(line, "\"")
		if ok && strings.TrimSpace(name) == identity+"\"" {
			matches++
		}
	}
	switch matches {
	case 1:
		return nil
	case 0:
		return errors.New("appbuild: no valid matching Developer ID Application identity with a private key in the signing keychain")
	default:
		return errors.New("appbuild: multiple valid Developer ID Application identities have the requested name")
	}
}
