# Application executable builds

From any working directory, run `omni build -config /path/to/project/omnigo.json`:

```json
{
  "package": "./cmd/myapp",
  "output": "build/myapp",
  "goos": "darwin",
  "goarch": "arm64",
  "before": [["npm", "--prefix", "ui", "run", "build"]]
}
```

Package and output paths resolve from the configuration directory. Target OS and
architecture are explicit; supported targets are darwin/windows/linux and
arm64/amd64. Commands in `before` are argument arrays, run sequentially without
shell expansion. They are trusted local project code and may modify files.
Omit them for Go-only applications. Build frontend assets into the directory
embedded by the application before compilation.

Desktop WebView templates set `"webview": true`. The builder passes the corresponding `omnigo_webview2` or `omnigo_webkitgtk` tag on Windows or Linux. Go control applications leave the option unset.

Two independent top-level options are available for desktop builds.

- `"goOnly": true` passes `-tags omnigo_goonly`. Use a Go main window and the Go toolchain profile. This excludes the root Web main window, assets, generated TypeScript, HTTP handlers, events and streams. Code using those APIs will fail to compile. The native lifecycle, services, single-instance control, open callbacks and Go registrations remain available. Four optional Inter faces are expanded on first use. An application can still bring in HTTP through its own dependencies. The builder rejects a combination with `webview` or a `web` or `studio` toolchain before executing preparation commands.
- `"strip": true` passes `-ldflags "-s -w"`. Leave it off when retaining symbols and DWARF information for debugging.

Omitted settings are false. New `omni init --template go` projects set `goOnly` to true and retain debugging information. Existing projects are unchanged. These options affect desktop compilation in `omni build`, `omni dev` and `omni package`. Use the same build tag when running tests for an application that opts in.

Go compilation always uses CGO_ENABLED=0 and trimpath. The executable is staged
next to its destination, checked for a nonempty regular file, then published by
rename. Compiler failure or cancellation preserves the previous executable and
removes staging. Rename failure is reported without deleting the old output;
replacement atomicity follows the host filesystem/OS guarantees. Preparation
commands are not transactional. Concurrent builds are not serialized.

Use `omni package` for an app bundle or installer. The
[distribution guide](../../docs/distribution.md) covers macOS signing and
notarization, Windows NSIS installers and Linux Debian packages. Validate
each package on its target system and supply the required WebView runtimes.

## macOS app and DMG

Add `bundle` to the same configuration, then run `omni package` on macOS:

```json
"bundle": {
  "name": "My App",
  "id": "com.example.myapp",
  "version": "1.0.0",
  "icon": "assets/AppIcon.icns",
  "licenses": ["LICENSE", "THIRD_PARTY_NOTICES.md"],
  "destination": "releases/1.0.0"
}
```

The destination must not exist. Packaging builds the executable, checks its
Mach-O architecture, creates the app bundle, signs it ad-hoc, creates a DMG
with an Applications shortcut, verifies it, and publishes the release directory.
Previous release directories are never intentionally overwritten. Use a unique
release destination; concurrent publishers to the same path are unsupported.

Supply a valid product ICNS icon and licenses for all components actually used.
The runtime PNG icon must still be embedded and set by application code. CEF
runtime embedding requires application-specific packaging.
The executable output and preparation commands from build are not rolled back
if a later packaging step fails. A packaged app still requires native launch,
window interaction and installation testing.

## Development rebuild/restart (macOS, Windows and Linux)

Add an explicit watch list and run `omni dev -config omnigo.json`:

```json
"dev": {
  "watch": ["cmd", "internal", "ui/src", "go.mod", "go.sum"],
  "args": []
}
```

The config itself is always watched. Every 300 ms the dev loop checks file
identity, size and modification time, plus change time on macOS and Linux.
It hashes new or changed files through a 32 KiB buffer. A metadata-only change
with identical content skips the build. Adding, removing or replacing files
is detected even when a replacement has the original size and timestamp.
Prefer atomic saves. An in-place edit that preserves every checked metadata
field can go undetected. The scan skips nested hidden directories and
node_modules. Do not include generated output paths, build/release
directories or the whole repository in the watch list. Rebuild runs the configured
before commands, so type generation can be added as an argument array, e.g.
`["omni", "generate", "-package", "./cmd/app", "-out", "ui/services.ts"]`.
Exclude that generated file from watch roots. Generation runs trusted project code.

To measure an idle scan, run
`CGO_ENABLED=0 go test ./internal/appbuild -run '^$' -bench '^BenchmarkDevWatchIdle$' -benchmem -benchtime=400ms -count=5`.
The benchmark warms the cache with 256 files of 64 KiB each. The `read-B/op`
metric counts file contents read per scan. Metadata queries still run on each
tick. The benchmark excludes compilation and application startup.

A configuration or build error leaves the running application alive. If a new
watch list fails its first build, edits to either the old or new sources trigger
a retry. After a successful build the binary, arguments and watch list all come
from the same configuration. Edits during a build are picked up on the next
scan. On macOS and Linux a successful build stops
its process group (TERM, then KILL after at most two seconds), waits for exit and
starts the new binary. SIGINT performs the same cleanup. Natural child exit ends
the dev session and nonzero exits are reported. Frontend edits run the configured
preparation commands and restart the process. Use the separate Vite development
server for HMR. Detached child sessions and preparation-command descendants are not
managed by this process-group implementation. On Windows, dev runs a private
copy and stops its Job Object on restart or shutdown. Dev requires a host-native
target. Build may still cross-compile.

Project templates and toolchain-aware doctor: [getting started](../../docs/getting-started.md). Current capabilities: [status](../../docs/status.md).
