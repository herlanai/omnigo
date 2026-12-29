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
	"unicode"
	"unicode/utf8"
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

var windowsDeviceName = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com[1-9¹²³]|lpt[1-9¹²³]) *(\.|$)`)
var installerLicenseName = regexp.MustCompile(`^[A-Za-z0-9_](?:[A-Za-z0-9_ .-]*[A-Za-z0-9_-])?$`)

func installerResources(files []bundleResource, install, remove *strings.Builder) error {
	// Resource source paths never reach makensis. Validate each component
	// used for the *destination*, including Win32's implicit aliases.
	var dirs []string
	seen := map[string]bool{}
	for i, file := range files {
		if !validResourceName(file.name) || strings.ContainsAny(file.name, `<>"|?*$`) {
			return fmt.Errorf("invalid Windows resource path %q", file.name)
		}
		parts := strings.Split(file.name, "/")
		dir := `$INSTDIR\resources`
		for j, part := range parts {
			if strings.HasSuffix(part, " ") || strings.HasSuffix(part, ".") || windowsDeviceName.MatchString(part) {
				return fmt.Errorf("invalid Windows resource name %q", part)
			}
			if !seen[dir] {
				seen[dir] = true
				dirs = append(dirs, dir)
			}
			if j == len(parts)-1 {
				fmt.Fprintf(install, "  SetOutPath \"%s\"\n  File \"/oname=%s\" \"resource%d\"\n", dir, part, i)
				fmt.Fprintf(remove, "  Delete \"%s\\%s\"\n", dir, part)
			} else {
				dir += `\` + part
			}
		}
	}
	// Remove only files listed in this payload, then their empty parents.
	for i := len(dirs) - 1; i >= 0; i-- {
		fmt.Fprintf(remove, "  RMDir \"%s\"\n", dirs[i])
	}
	return nil
}

func installerText(s string) (string, error) {
	if !utf8.ValidString(s) || strings.ContainsFunc(s, unicode.IsControl) || strings.Contains(s, "$") {
		return "", errors.New("invalid Windows installer text (omit $ and control characters)")
	}
	return strings.ReplaceAll(s, `"`, `$\"`), nil
}

// Advertise per-user candidates without assigning a file extension's default
// value, modifying UserChoice or claiming another application's URL scheme.
// Capabilities live under this installation's existing uninstall key.
func installerAssociations(b *BundleConfig, name string, install, remove *strings.Builder) error {
	if len(b.FileAssociations)+len(b.URLSchemes) == 0 {
		return nil
	}
	const caps = `${Key}\Capabilities`
	const open = `'"$INSTDIR\app.exe" "%1"'`
	app := "OmniGo." + b.ID
	fmt.Fprintf(install, `  WriteRegStr HKCU "%[1]s" "ApplicationName" "%[2]s"
  WriteRegStr HKCU "%[1]s" "ApplicationDescription" "%[2]s"
  WriteRegStr HKCU "Software\RegisteredApplications" "%[3]s" "%[1]s"
`, caps, name, app)
	fmt.Fprintf(remove, `  ReadRegStr $0 HKCU "Software\RegisteredApplications" "%[1]s"
  StrCmp $0 "%[2]s" 0 +2
  DeleteRegValue HKCU "Software\RegisteredApplications" "%[1]s"
`, app, caps)

	class := func(id, description string, url bool) {
		key := `Software\Classes\` + id
		fmt.Fprintf(install, `  WriteRegStr HKCU "%[1]s" "" "%[2]s"
  WriteRegStr HKCU "%[1]s" "OmniGoOwner" "%[3]s"
  WriteRegStr HKCU "%[1]s\shell\open\command" "" %[4]s
`, key, description, app, open)
		fmt.Fprintf(remove, `  ReadRegStr $0 HKCU "%[1]s" "OmniGoOwner"
  ReadRegStr $1 HKCU "%[1]s\shell\open\command" ""
  ${If} $0 == "%[2]s"
  ${AndIf} $1 == %[3]s
    DeleteRegValue HKCU "%[1]s\shell\open\command" ""
    DeleteRegKey /ifempty HKCU "%[1]s\shell\open\command"
    DeleteRegKey /ifempty HKCU "%[1]s\shell\open"
    DeleteRegKey /ifempty HKCU "%[1]s\shell"
    DeleteRegValue HKCU "%[1]s" "OmniGoOwner"
    DeleteRegValue HKCU "%[1]s" ""
`, key, app, open)
		if url {
			fmt.Fprintf(install, "  WriteRegStr HKCU \"%s\" \"URL Protocol\" \"\"\n", key)
			fmt.Fprintf(remove, "    DeleteRegValue HKCU \"%s\" \"URL Protocol\"\n", key)
		}
		fmt.Fprintf(remove, "    DeleteRegKey /ifempty HKCU \"%s\"\n  ${EndIf}\n", key)
	}
	for _, a := range b.FileAssociations {
		label, err := installerText(a.Name)
		if err != nil {
			return err
		}
		for _, ext := range a.Ext {
			prog := app + ".File." + ext
			if !extensionPattern.MatchString(ext) || len(prog) > 255 {
				return fmt.Errorf("invalid Windows file extension %q", ext)
			}
			class(prog, label, false)
			key := `Software\Classes\.` + ext + `\OpenWithProgids`
			fmt.Fprintf(install, "  WriteRegStr HKCU \"%s\\FileAssociations\" \".%s\" \"%s\"\n", caps, ext, prog)
			fmt.Fprintf(install, "  WriteRegBin HKCU \"%s\" \"%s\" \"\"\n", key, prog)
			fmt.Fprintf(remove, "  DeleteRegValue HKCU \"%s\" \"%s\"\n  DeleteRegKey /ifempty HKCU \"%s\"\n", key, prog, key)
		}
	}
	if len(b.URLSchemes) > 0 {
		prog := app + ".URL"
		class(prog, "URL:"+name, true)
		for _, scheme := range b.URLSchemes {
			if !schemePattern.MatchString(scheme) || len(scheme) > 255 {
				return fmt.Errorf("invalid Windows URL scheme %q", scheme)
			}
			fmt.Fprintf(install, "  WriteRegStr HKCU \"%s\\URLAssociations\" \"%s\" \"%s\"\n", caps, scheme, prog)
			// HKCR is the merged per-machine and per-user view. Create a bare
			// protocol handler only on ERROR_FILE_NOT_FOUND, never on access errors.
			fmt.Fprintf(install, `  System::Call 'advapi32::RegOpenKeyExW(p 0x80000000, w "%s", i 0, i 0x20019, *p .r1) i.r0'
  ${If} $0 == 0
    System::Call 'advapi32::RegCloseKey(p r1)'
  ${ElseIf} $0 == 2
`, scheme)
			class(scheme, "URL:"+name, true)
			install.WriteString("  ${EndIf}\n")
		}
	}
	const notify = "  System::Call 'shell32::SHChangeNotify(i 0x08000000, i 0, p 0, p 0)'\n"
	install.WriteString(notify)
	remove.WriteString(notify)
	return nil
}

// Stage under fixed relative filenames so host paths never enter NSIS source.
// Only the application ID and validated path components appear in file operations.
func installerScript(b *BundleConfig, web bool) (string, error) {
	name, err := installerText(b.Name)
	if err != nil || windowsDeviceName.MatchString(b.ID) || !regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.-]*$`).MatchString(b.ID) || !regexp.MustCompile(`^[0-9.]+$`).MatchString(b.Version) {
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
	if err := installerResources(b.resourceFiles, &install, &remove); err != nil {
		return "", err
	}
	if err := installerAssociations(b, name, &install, &remove); err != nil {
		return "", err
	}
	return fmt.Sprintf(`# -*- coding: utf-8 -*-
Unicode true
!include LogicLib.nsh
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
`, name, b.ID, b.Version, install.String(), remove.String()), nil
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
	for i, file := range b.resourceFiles {
		if err = ctx.Err(); err != nil {
			return err
		}
		if err = copyRegular(file.source, filepath.Join(stage, fmt.Sprintf("resource%d", i)), 0644); err != nil {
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
