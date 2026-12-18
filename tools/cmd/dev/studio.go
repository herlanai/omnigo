package main

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

func studio(ctx context.Context, root, mode string) error {
	mac := runtime.GOOS == "darwin"
	output := filepath.Join(root, "build/studio")
	bundle := filepath.Join(output, "omnigo-studio")
	if mac {
		bundle = filepath.Join(output, "Omni Studio.app")
	}
	contents := bundle
	if mac {
		contents = filepath.Join(bundle, "Contents")
	}
	binary := filepath.Join(contents, "MacOS", "omnigo-studio")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	if mode == "start" {
		return run(ctx, binary)
	}
	cef := filepath.Join(root, "build/chromium-runtime/Omni Browser.app")
	if mac && mode == "package" {
		// A release exposes the Chromium demo even on machines without a checkout.
		if _, err := os.Stat(filepath.Join(cef, "Contents/MacOS/Omni Browser")); os.IsNotExist(err) {
			if err := setupChromium(ctx, nil); err != nil {
				return fmt.Errorf("prepare Chromium for Studio: %w", err)
			}
		} else if err != nil {
			return err
		}
		if err := run(ctx, "codesign", "--verify", "--deep", "--strict", cef); err != nil {
			return fmt.Errorf("invalid Chromium runtime; rebuild it with pnpm setup:chromium: %w", err)
		}
	}
	if err := catalog(); err != nil {
		return err
	}
	if err := copyTree("omniweb/client/index.ts", "examples/studio/ui/src/lib/omniweb.ts"); err != nil {
		return err
	}
	if err := run(ctx, "pnpm", "--filter", "@omnigo/studio-ui", "build"); err != nil {
		return err
	}
	if err := os.RemoveAll("examples/studio/web/assets"); err != nil {
		return err
	}
	if err := copyTree("examples/studio/ui/dist/client", "examples/studio/web"); err != nil {
		return err
	}
	if err := run(ctx, "go", "run", "./examples/studio/cmd/appicon", "-out", filepath.Join(output, "AppIcon.icns"), "-preview", "examples/studio/assets/app-icon.png"); err != nil {
		return err
	}
	if err := os.RemoveAll(bundle); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(binary), 0755); err != nil {
		return err
	}
	if err := run(ctx, "go", "build", "-trimpath", "-o", binary, "./examples/studio/cmd/studio"); err != nil {
		return err
	}
	resources := filepath.Join(contents, "Resources")
	if err := licenses(ctx, filepath.Join(resources, "licenses")); err != nil {
		return err
	}
	if mac {
		if os.Getenv("OMNI_STUDIO_BUNDLE_GS") == "1" {
			if err := bundleGeneralUser(root, resources); err != nil {
				return err
			}
		}
		if err := copyTree(filepath.Join(output, "AppIcon.icns"), filepath.Join(resources, "AppIcon.icns")); err != nil {
			return err
		}
		if _, err := os.Stat(cef); os.IsNotExist(err) && mode != "package" {
			fmt.Println("CEF runtime not installed; run go run ./tools/cmd/dev chromium to include the browser.")
		} else if err != nil {
			return err
		} else {
			if err = run(ctx, "ditto", cef, filepath.Join(resources, "chromium/Omni Browser.app")); err != nil {
				return err
			}
		}
	}
	for _, name := range []string{"README.md", "THIRD_PARTY_NOTICES.md"} {
		if err := copyTree(filepath.Join("examples/studio", name), filepath.Join(resources, name)); err != nil {
			return err
		}
	}
	if mac {
		if err := os.WriteFile(filepath.Join(contents, "Info.plist"), []byte(studioPlist), 0644); err != nil {
			return err
		}
		if err := run(ctx, "codesign", "--force", "--sign", "-", bundle); err != nil {
			return err
		}
		if err := run(ctx, "/System/Library/Frameworks/CoreServices.framework/Frameworks/LaunchServices.framework/Support/lsregister", "-f", bundle); err != nil {
			return err
		}
	}
	fmt.Printf("Studio built: %s\nRun with go run ./tools/cmd/dev start. Native host: macOS amd64/arm64; Windows/Linux hosts remain unavailable.\n", bundle)
	if mode == "dev" {
		return run(ctx, binary)
	}
	if mode == "package" {
		platform := runtime.GOOS
		arch := runtime.GOARCH
		if platform == "windows" {
			platform = "win32"
		}
		if arch == "amd64" {
			arch = "x64"
		}
		archive := filepath.Join(output, "omnigo-studio-"+platform+"-"+arch)
		if mac {
			image := archive + ".dmg"
			if err := studioDiskImage(ctx, bundle, image); err != nil {
				return err
			}
			fmt.Printf("Disk image: %s\n", image)
			archive += ".zip"
			if err := run(ctx, "ditto", "-c", "-k", "--keepParent", bundle, archive); err != nil {
				return err
			}
		} else {
			archive += ".tar.gz"
			if err := run(ctx, "tar", "-czf", archive, "-C", output, filepath.Base(bundle)); err != nil {
				return err
			}
		}
		fmt.Printf("Package: %s\n", archive)
		if mac {
			fmt.Println("Ad-hoc signed for local validation. Developer ID signing and notarization are not configured.")
		}
	}
	return nil
}

// Only bundle the verified GeneralUser release together with its license.
func bundleGeneralUser(root, resources string) error {
	for _, asset := range []struct{ file, dir, sum string }{
		{"GeneralUser-GS-LICENSE.txt", "licenses", "7b32efefdf95ce38a043799f0659853ddc00fbaa14d8c50f0aca16b9b8b405be"},
		{"GeneralUser-GS.sf2", "", "9575028c7a1f589f5770fccc8cff2734566af40cd26ed836944e9a5152688cfe"},
	} {
		data, err := os.ReadFile(filepath.Join(root, "build", "motion", asset.file))
		if err != nil {
			return err
		}
		if fmt.Sprintf("%x", sha256.Sum256(data)) != asset.sum {
			return fmt.Errorf("unexpected GeneralUser GS release file %s", asset.file)
		}
		if err := os.WriteFile(filepath.Join(resources, asset.dir, asset.file), data, 0644); err != nil {
			return err
		}
	}
	return nil
}

func studioDiskImage(ctx context.Context, bundle, output string) error {
	staging, err := os.MkdirTemp(filepath.Dir(output), ".studio-dmg-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(staging)
	volume := filepath.Join(staging, "volume")
	if err := os.Mkdir(volume, 0755); err != nil {
		return err
	}
	if err := run(ctx, "ditto", bundle, filepath.Join(volume, filepath.Base(bundle))); err != nil {
		return err
	}
	if err := os.Symlink("/Applications", filepath.Join(volume, "Applications")); err != nil {
		return err
	}
	image := filepath.Join(staging, filepath.Base(output))
	if err := run(ctx, "hdiutil", "create", "-volname", "Omni Studio", "-srcfolder", volume, "-format", "UDZO", image); err != nil {
		return err
	}
	return os.Rename(image, output)
}

const studioPlist = `<?xml version="1.0" encoding="UTF-8"?><!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd"><plist version="1.0"><dict><key>CFBundleExecutable</key><string>omnigo-studio</string><key>CFBundleIdentifier</key><string>dev.omnigo.studio</string><key>CFBundleName</key><string>Omni Studio</string><key>CFBundleDisplayName</key><string>Omni Studio</string><key>CFBundleVersion</key><string>2</string><key>CFBundleShortVersionString</key><string>0.1.0</string><key>CFBundleIconFile</key><string>AppIcon.icns</string><key>CFBundlePackageType</key><string>APPL</string><key>NSHighResolutionCapable</key><true/></dict></plist>`
