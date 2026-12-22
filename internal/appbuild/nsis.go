package appbuild

import (
	"context"
	"debug/pe"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Verify the payload, not the bitness of the NSIS bootstrap executable.
func checkPE(path, arch string, dll bool) error {
	file, err := pe.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	machine := map[string]uint16{"amd64": pe.IMAGE_FILE_MACHINE_AMD64, "arm64": pe.IMAGE_FILE_MACHINE_ARM64}[arch]
	if machine != file.Machine || (file.Characteristics&pe.IMAGE_FILE_DLL != 0) != dll || file.Characteristics&pe.IMAGE_FILE_EXECUTABLE_IMAGE == 0 {
		return fmt.Errorf("unexpected PE image type or architecture: %s", path)
	}
	return nil
}

var windowsDeviceName = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com[1-9]|lpt[1-9]) *(\.|$)`)
var installerLicenseName = regexp.MustCompile(`^[A-Za-z0-9_](?:[A-Za-z0-9_ .-]*[A-Za-z0-9_-])?$`)

// Stage under fixed relative filenames so host paths never enter NSIS source.
// Only the application ID and validated basenames appear in file operations.
func installerScript(b *BundleConfig, web bool) (string, error) {
	if strings.ContainsAny(b.Name, "\r\n$") || windowsDeviceName.MatchString(b.ID) || !regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.-]*$`).MatchString(b.ID) || !regexp.MustCompile(`^[0-9.]+$`).MatchString(b.Version) {
		return "", errors.New("unsupported Windows installer metadata (omit $ in the display name)")
	}
	var install, remove strings.Builder
	if web {
		install.WriteString("  File \"WebView2Loader.dll\"\n")
		remove.WriteString("  Delete \"$INSTDIR\\WebView2Loader.dll\"\n")
	}
	install.WriteString("  SetOutPath \"$INSTDIR\\licenses\"\n")
	seen := map[string]bool{}
	for i, path := range b.Licenses {
		name := filepath.Base(path)
		key := strings.ToLower(name)
		if !installerLicenseName.MatchString(name) || windowsDeviceName.MatchString(name) || seen[key] {
			return "", fmt.Errorf("invalid or duplicate installer license name %q", name)
		}
		seen[key] = true
		fmt.Fprintf(&install, "  File \"/oname=%s\" \"license%d\"\n", name, i)
		fmt.Fprintf(&remove, "  Delete \"$INSTDIR\\licenses\\%s\"\n", name)
	}
	return fmt.Sprintf(`# -*- coding: utf-8 -*-
Unicode true
RequestExecutionLevel user
Name "%[1]s"
OutFile "bundle.exe"
SetCompressor /SOLID lzma
InstallDir "$LOCALAPPDATA\Programs\%[2]s"
Page instfiles
UninstPage uninstConfirm
UninstPage instfiles
!define Key "Software\Microsoft\Windows\CurrentVersion\Uninstall\%[2]s"
Section
  StrCmp "$INSTDIR" "$LOCALAPPDATA\Programs\%[2]s" +2
  Abort "Invalid installation path"
  IfFileExists "$INSTDIR\*.*" 0 install
  ReadRegStr $0 HKCU "${Key}" "InstallLocation"
  StrCmp $0 "$INSTDIR" install
  Abort "Directory already in use"
install:
  SetOutPath "$INSTDIR"
  File "app.exe"
%[4]s  SetOutPath "$INSTDIR"
  WriteUninstaller "$INSTDIR\Uninstall.exe"
  CreateShortCut "$SMPROGRAMS\%[2]s.lnk" "$INSTDIR\app.exe"
  WriteRegStr HKCU "${Key}" "DisplayName" "%[1]s"
  WriteRegStr HKCU "${Key}" "DisplayVersion" "%[3]s"
  WriteRegStr HKCU "${Key}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${Key}" "DisplayIcon" "$INSTDIR\app.exe"
  WriteRegStr HKCU "${Key}" "UninstallString" '"$INSTDIR\Uninstall.exe"'
  IfErrors 0 +2
  Abort "Installation incomplete"
SectionEnd
Section "Uninstall"
  ReadRegStr $0 HKCU "${Key}" "InstallLocation"
  StrCmp "$INSTDIR" "$LOCALAPPDATA\Programs\%[2]s" +2
  Abort "Invalid installation path"
  StrCmp "$INSTDIR" "$0" +2
  Abort "Unknown installation"
  ClearErrors
  Delete "$INSTDIR\app.exe"
  IfErrors 0 +2
  Abort "Close the application before removing it"
%[5]s  RMDir "$INSTDIR\licenses"
  Delete "$SMPROGRAMS\%[2]s.lnk"
  Delete "$INSTDIR\Uninstall.exe"
  RMDir "$INSTDIR"
  DeleteRegKey HKCU "${Key}"
SectionEnd
`, strings.ReplaceAll(b.Name, `"`, `$\"`), b.ID, b.Version, install.String(), remove.String()), nil
}

func packageNSIS(ctx context.Context, dir, stage, release, binary string, c Config, opts PackageOptions, output io.Writer) error {
	b := c.Bundle
	if err := checkPE(binary, c.GOARCH, false); err != nil {
		return err
	}
	script, err := installerScript(b, c.WebView)
	if err != nil {
		return err
	}
	payload := filepath.Join(stage, "app.exe")
	if err = copyRegular(binary, payload, 0755); err != nil {
		return err
	}
	if c.WebView {
		if b.WebView2Loader == "" {
			return errors.New("Windows WebView requires bundle.webView2Loader pointing to WebView2Loader.dll")
		}
		loader := filepath.Join(stage, "WebView2Loader.dll")
		if err = copyRegular(resolve(dir, b.WebView2Loader), loader, 0644); err != nil {
			return err
		}
		if err = checkPE(loader, c.GOARCH, true); err != nil {
			return err
		}
	}
	for i, path := range b.Licenses {
		if err = copyRegular(resolve(dir, path), filepath.Join(stage, fmt.Sprintf("license%d", i)), 0644); err != nil {
			return err
		}
	}
	if err = os.WriteFile(filepath.Join(stage, "setup.nsi"), []byte(script), 0644); err != nil {
		return err
	}
	run := func(argv ...string) error { return Execute(ctx, stage, argv, os.Environ(), output) }
	sign := func(path string) error {
		if opts.WindowsCert == "" {
			return nil
		}
		if err := run("signtool", "sign", "/fd", "SHA256", "/sha1", opts.WindowsCert, path); err != nil {
			return err
		}
		return run("signtool", "verify", "/pa", path)
	}
	if err = sign(payload); err != nil {
		return err
	}
	if err = run("makensis", "setup.nsi"); err != nil {
		return fmt.Errorf("makensis: %w", err)
	}
	setup := filepath.Join(stage, "bundle.exe")
	if err = sign(setup); err != nil {
		return err
	}
	return os.Rename(setup, filepath.Join(release, b.ID+"-"+b.Version+"-windows-"+c.GOARCH+"-setup.exe"))
}
