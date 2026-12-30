#!/bin/sh
set -eu
cd "$(dirname "$0")"
test "$(go env GOHOSTOS)" = darwin
test "$(go env GOHOSTARCH)" = arm64
export CGO_ENABLED=0
go run ../studio/cmd/appicon -source assets/app-icon.svg -out ../../build/liquidclass-bin/AppIcon.icns -preview assets/app-icon.png
out=../../build/liquidclass-bin
mkdir -p "$out"
CGO_ENABLED=0 go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Dir}}{{end}}{{end}}' . > "$out/modules"
sort -u "$out/modules" > "$out/dependencies"
{
  printf 'Lucide icons\n'
  cat ../../omniui/icon/lucide/LICENSE
  printf '\nGo runtime and standard library\n'
  cat "$(go env GOROOT)/LICENSE"
  cat "$(go list -m -f '{{.Dir}}' golang.org/x/image)/font/gofont/ttfs/README"
  while read -r module directory; do
    [ -n "$module" ] || continue
    printf '\n%s\n' "$module"
    cat "$directory/LICENSE"
  done < "$out/dependencies"
} > "$out/ThirdParty.txt"

go run ../../cmd/omni package -config omnigo.json
