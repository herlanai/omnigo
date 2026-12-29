#!/bin/sh
set -eu
cd "$(dirname "$0")/.."

go test ./...
CGO_ENABLED=0 go test -tags omnigo_goonly . ./internal/apphost ./omniui/baseui
# Exercise resolved embedding levels and visual order against the pinned Unicode fixtures.
OMNIGO_BIDI_CORPUS="$(go list -m -f '{{.Dir}}' github.com/go-text/typesetting)/bidi/test" \
  go test -count=1 -run '^TestEditorUnicodeOrder$' ./omniui/baseui
go vet ./...
go test -race ./...
node --test omniweb/client/*.test.ts

# Exercise the js/wasm host, which desktop package builds exclude.
CGO_ENABLED=0 GOOS=js GOARCH=wasm go build ./omniwindow/browser ./examples/wasm-counter

for target in darwin/arm64 darwin/amd64 linux/amd64 linux/arm64 windows/amd64 windows/arm64; do
  target_os=${target%/*}
  target_arch=${target#*/}
  CGO_ENABLED=0 GOOS="$target_os" GOARCH="$target_arch" go build ./...
  CGO_ENABLED=0 GOOS="$target_os" GOARCH="$target_arch" go build -tags omnigo_goonly . ./examples/desktop-counter
done

# Cross-compilation checks core portability, not working desktop drivers.
go run ./examples/lifecycle

# Optional WebView backends must select and compile their actual implementations.
for target_arch in amd64 arm64; do
  CGO_ENABLED=0 GOOS=windows GOARCH="$target_arch" go build -tags omnigo_webview2 ./...
  CGO_ENABLED=0 GOOS=linux GOARCH="$target_arch" go build -tags omnigo_webkitgtk ./...
done
