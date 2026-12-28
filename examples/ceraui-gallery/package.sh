#!/bin/sh
set -eu
cd "$(dirname "$0")"
export CGO_ENABLED=0
go run ../studio/cmd/appicon -source assets/app-icon.svg -out ../../build/ceraui-bin/AppIcon.icns -preview assets/app-icon.png
out=../../build/ceraui-bin
mkdir -p "$out"
CGO_ENABLED=0 go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Dir}}{{end}}{{end}}' . > "$out/modules"
sort -u "$out/modules" > "$out/dependencies"
{
  printf 'Lucide icons\n'
  cat ../../omniui/icon/lucide/LICENSE
  printf '\nGo runtime and standard library\n'
  cat "$(go env GOROOT)/LICENSE"
  while read -r module directory; do
    [ -n "$module" ] || continue
    printf '\n%s\n' "$module"
    cat "$directory/LICENSE"
  done < "$out/dependencies"
} > "$out/ThirdParty.txt"

go run ../../cmd/omni package -config omnigo.json
