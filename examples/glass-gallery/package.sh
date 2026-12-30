#!/bin/sh
set -eu
cd "$(dirname "$0")/../.."

test "$(go env GOHOSTOS)" = darwin
test "$(go env GOHOSTARCH)" = arm64
export CGO_ENABLED=0 GOOS=darwin GOARCH=arm64
out="$PWD/build/glass-suite"
app="$out/Glass Gallery.app"
assets="$PWD/examples/glass-gallery/assets"
resources="$app/Contents/Resources"
licenses="$resources/licenses"
mkdir -p "$app/Contents/MacOS" "$licenses"
go run ./examples/studio/cmd/appicon -source "$assets/app-icon.svg" -out "$resources/AppIcon.icns" -preview "$assets/app-icon.png"
go build -trimpath -ldflags '-s -w' -o "$app/Contents/MacOS/glass-gallery" ./examples/glass-gallery
cat > "$app/Contents/Info.plist" <<'PLIST'
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>CFBundleExecutable</key><string>glass-gallery</string>
<key>CFBundleIdentifier</key><string>dev.omnigo.glass-gallery</string>
<key>CFBundleName</key><string>Glass Gallery</string>
<key>CFBundleDisplayName</key><string>Glass Gallery</string>
<key>CFBundleVersion</key><string>3</string>
<key>CFBundleShortVersionString</key><string>0.2.1</string>
<key>CFBundleIconFile</key><string>AppIcon.icns</string>
<key>CFBundlePackageType</key><string>APPL</string>
<key>NSHighResolutionCapable</key><true/>
</dict></plist>
PLIST
go list -deps -f '{{with .Module}}{{.Path}}|{{.Dir}}{{end}}' ./examples/glass-gallery | sort -u > "$out/modules.txt"
while IFS='|' read -r name dir; do
  test -n "$name" || continue
  label=$(printf '%s' "$name" | tr / _)
  install -m 0644 "$dir/LICENSE" "$licenses/$label-LICENSE.txt"
  if test "$name" = golang.org/x/image; then install -m 0644 "$dir/font/gofont/ttfs/README" "$licenses/Go-fonts.txt"; fi
done < "$out/modules.txt"
install -m 0644 "$(go env GOROOT)/LICENSE" "$licenses/Go-LICENSE.txt"
install -m 0644 omniui/baseui/fonts/inter/OFL.txt "$licenses/Inter-OFL.txt"
install -m 0644 omniui/icon/lucide/LICENSE "$licenses/Lucide-LICENSE.txt"
install -m 0644 omniui/plugins/liquidclass/LICENSE-LiquidUIKit "$licenses/LiquidUIKit-LICENSE.txt"
plutil -lint "$app/Contents/Info.plist"
file "$app/Contents/MacOS/glass-gallery" "$resources/AppIcon.icns"
codesign --force --sign - "$app"
codesign --verify --strict --verbose=2 "$app"
stage=$(mktemp -d "${TMPDIR:-/tmp}/omnigo-glass.XXXXXX")
echo "$stage" > "$out/staging.txt"
ditto "$app" "$stage/Glass Gallery.app"
ln -s /Applications "$stage/Applications"
ls -la "$stage"
hdiutil create -volname "Glass Gallery" -srcfolder "$stage" -ov -format UDZO "$out/glass-gallery-darwin-arm64.dmg"
hdiutil verify "$out/glass-gallery-darwin-arm64.dmg"
