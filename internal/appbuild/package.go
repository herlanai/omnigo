package appbuild

import (
	"bytes"
	"context"
	"debug/macho"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
)

type BundleConfig struct {
	Name           string   `json:"name"`
	ID             string   `json:"id"`
	Version        string   `json:"version"`
	Icon           string   `json:"icon"`
	Licenses       []string `json:"licenses"`
	Destination    string   `json:"destination"`
	LinuxIcon      string   `json:"linuxIcon,omitempty"`
	WebView2Loader string   `json:"webView2Loader,omitempty"`
}

func plistString(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}
func copyRegular(src, dst string, mode os.FileMode) error {
	info, err := os.Lstat(src)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("not a regular file: %s", src)
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, in)
	if err := errors.Join(copyErr, out.Close()); err != nil {
		return errors.Join(err, os.Remove(dst))
	}
	return nil
}

// PackageMac builds a fresh release directory containing a signed app and DMG.
// Existing destinations are rejected, never deleted or partially overwritten.
// Signing is ad-hoc for local validation; no notarization is claimed.
func PackageMac(ctx context.Context, config string, output io.Writer) (string, error) {
	if runtime.GOOS != "darwin" {
		return "", errors.New("appbuild: macOS packaging requires a macOS host")
	}
	dir, c, err := loadConfig(config)
	if err != nil {
		return "", err
	}
	if c.GOOS != "darwin" {
		return "", errors.New("appbuild: macOS packaging requires a darwin target")
	}
	return packageProject(ctx, dir, c, PackageOptions{}, output)
}

func packageApplicationMac(ctx context.Context, dir, stage, release, binary string, c Config, opts PackageOptions, output io.Writer) error {
	b := c.Bundle
	executable, err := macho.Open(binary)
	if err != nil {
		return err
	}
	cpu := executable.Cpu
	executable.Close()
	if (c.GOARCH == "arm64" && cpu != macho.CpuArm64) || (c.GOARCH == "amd64" && cpu != macho.CpuAmd64) {
		return errors.New("appbuild: executable architecture mismatch")
	}
	app := filepath.Join(release, b.Name+".app")
	contents := filepath.Join(app, "Contents")
	for _, sub := range []string{"MacOS", "Resources/licenses"} {
		if err = os.MkdirAll(filepath.Join(contents, sub), 0755); err != nil {
			return err
		}
	}
	if err = copyRegular(binary, filepath.Join(contents, "MacOS", "app"), 0755); err != nil {
		return err
	}
	if err = copyRegular(resolve(dir, b.Icon), filepath.Join(contents, "Resources", "AppIcon.icns"), 0644); err != nil {
		return err
	}
	for _, license := range b.Licenses {
		if err = copyRegular(resolve(dir, license), filepath.Join(contents, "Resources/licenses", filepath.Base(license)), 0644); err != nil {
			return err
		}
	}
	plist := `<?xml version="1.0" encoding="UTF-8"?><!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd"><plist version="1.0"><dict>`
	for _, pair := range [][2]string{{"CFBundleName", b.Name}, {"CFBundleDisplayName", b.Name}, {"CFBundleIdentifier", b.ID}, {"CFBundleShortVersionString", b.Version}, {"CFBundleVersion", b.Version}, {"CFBundleExecutable", "app"}, {"CFBundleIconFile", "AppIcon.icns"}, {"CFBundlePackageType", "APPL"}} {
		plist += "<key>" + pair[0] + "</key><string>" + plistString(pair[1]) + "</string>"
	}
	plist += `<key>NSHighResolutionCapable</key><true/></dict></plist>`
	if err = os.WriteFile(filepath.Join(contents, "Info.plist"), []byte(plist), 0644); err != nil {
		return err
	}
	run := func(args ...string) error { return Execute(ctx, dir, args, os.Environ(), output) }
	if err = signMacArtifact(run, opts, app, filepath.Join(stage, "app.zip")); err != nil {
		return err
	}
	imageRoot := filepath.Join(stage, "image")
	if err = os.Mkdir(imageRoot, 0755); err != nil {
		return err
	}
	if err = run("ditto", app, filepath.Join(imageRoot, b.Name+".app")); err != nil {
		return err
	}
	if err = os.Symlink("/Applications", filepath.Join(imageRoot, "Applications")); err != nil {
		return err
	}
	dmg := filepath.Join(release, b.Name+"-darwin-"+c.GOARCH+".dmg")
	if err = run("hdiutil", "create", "-volname", b.Name, "-srcfolder", imageRoot, "-format", "UDZO", dmg); err != nil {
		return err
	}
	if err = run("hdiutil", "verify", dmg); err != nil {
		return err
	}
	if opts.Sign != "" {
		return signMacArtifact(run, opts, dmg, "")
	}
	return nil
}

// archive is the temporary zip for an application. A disk image can be
// submitted directly. A failed step always aborts release publication.
func signMacArtifact(run func(...string) error, opts PackageOptions, path, archive string) error {
	args := []string{"codesign", "--force", "--sign", "-"}
	if opts.Sign != "" {
		args = []string{"codesign", "--force", "--sign", opts.Sign, "--timestamp"}
		if archive != "" {
			args = append(args, "--options", "runtime")
		}
	}
	if err := run(append(args, path)...); err != nil {
		return err
	}
	if err := run("codesign", "--verify", "--strict", path); err != nil {
		return err
	}
	if opts.NotaryProfile == "" {
		return nil
	}
	upload := path
	if archive != "" {
		if err := run("ditto", "-c", "-k", "--keepParent", path, archive); err != nil {
			return err
		}
		upload = archive
	}
	if err := run("xcrun", "notarytool", "submit", upload, "--keychain-profile", opts.NotaryProfile, "--wait"); err != nil {
		return err
	}
	if err := run("xcrun", "stapler", "staple", path); err != nil {
		return err
	}
	if err := run("xcrun", "stapler", "validate", path); err != nil {
		return err
	}
	return run("codesign", "--verify", "--strict", path)
}
