<div align="center">
  <img src="docs/images/omnigo.svg" alt="OmniGo" width="96" height="96">
  <h1>OmniGo</h1>
  <p><strong>Build desktop apps in Go. Bring your ideas to the screen.</strong></p>
  <p>Go controls · Web interfaces · Typed services · Optional plugins</p>
  <p><a href="README.zh-CN.md">简体中文</a> / <strong>English</strong></p>
  <p><a href="#quick-start">Quick start</a> · <a href="examples/studio/README.md">Studio</a> · <a href="docs/architecture.md">Architecture</a> · <a href="examples">Examples</a></p>
</div>

---

OmniGo is a Go desktop application framework under active development. Compose windows, interfaces, and services with declarative configuration; let the framework manage execution, resource hosting, and shutdown.

> **Developer preview**: APIs may change. macOS Apple Silicon is the primary platform with native validation. See the support matrix below for platform-specific limits.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/controls-dark.png">
  <img src="docs/images/controls-light.png" alt="OmniGo controls rendered in Go: charts, forms, sliders, text inputs, and switches" width="100%">
</picture>

<p align="center"><sub>Actual Go-rendered example · Light and dark artwork follows your document theme · Illustrative data</sub></p>

## Why OmniGo

| Capability | What it enables |
| --- | --- |
| **Interfaces written in Go** | Compose controls, layouts, themes, and events with `baseui`; keep interface state in Go. |
| **A small application entry point** | Declare an app with `omnigo.Run`; register typed calls with `Query` and `Method`. |
| **Native and Web interfaces** | Use Go content windows or connect a Web frontend to Go services through OmniWeb. |
| **Managed lifetimes** | Register background services for cooperative cancellation and cleanup; dispatch results back to the UI. |
| **Optional extensions** | Select Markdown, terminal, database, browser, and other plugins according to their documented implementation status. |
| **Inspectable performance** | Desktop Go windows default to [GPU rendering](omniui/baseui/gpu) with direct presentation via Metal, DXGI or EGL where available, and CPU fallback. See the [performance benchmarks](docs/performance.md). |

[Window state and testing](docs/window-state.md) · [Typed signals and lazy memos](omniui/state) · [Headless Go window tests](apptest/window_test.go)

[2D and 3D game runtime](omniui/plugins/game) · [Game controls and glTF loading](omniui/plugins/game/ui) · [Game Lab and level editors](docs/game-lab.md) · [Play, reload, review and export](docs/game-export.md) · [Metal rendering and benchmarks](omniui/plugins/game/gpu)

<a id="quick-start"></a>

## Quick start

Requires **Go 1.26+**. Clone the repository and run a native counter. GoWindow uses AppKit on macOS, Win32 on Windows and X11 on Linux (libX11.so.6 and DISPLAY). Windows and Linux are experimental. See the [desktop roadmap](docs/desktop-roadmap.md) and [GPU layers example](examples/gpu-layers).

```sh
git clone https://github.com/herlanai/omnigo.git
cd omnigo
CGO_ENABLED=0 go run ./examples/desktop-counter
```

A complete Go window application:

```go
package main

import (
    "fmt"
    "log"

    "github.com/herlanai/omnigo"
    ui "github.com/herlanai/omnigo/omniui/baseui"
)

func main() {
    err := omnigo.Run(omnigo.Options{
        GoWindow: func(omnigo.WindowEnvironment) (omnigo.ContentWindowOptions, error) {
            count := 0
            return omnigo.ContentWindowOptions{
                Title: "Hello, OmniGo", Width: 480, Height: 300,
                View: func() *ui.Element {
                    return ui.Column("root",
                        ui.Heading("title", "Hello, OmniGo", 1),
                        ui.Text("count", fmt.Sprintf("Count: %d", count)),
                        ui.Button("add", "Add one", func() { count++ }),
                    ).Padding(24).Gap(16)
                },
            }, nil
        },
    })
    if err != nil {
        log.Fatal(err)
    }
}
```

Ordinary Go control applications do not need Node.js. Keep UI state on its UI goroutine; use dispatch facilities such as the window's `RunTask` to apply background results.

## Explore Omni Studio

Studio brings together controls, icons, WebView, an optional browser, and process metrics. Its main window hosts a Web interface; Go control demos run in native windows.

Requires **Node.js 24+ and pnpm 10.33**. Run from the repository root:

```sh
pnpm install --frozen-lockfile
pnpm dev       # Build and launch Studio
pnpm build     # Produce build/studio/Omni Studio.app
pnpm start     # Launch the existing build
pnpm package   # Create a distribution archive
```

The **optional Chromium demo** requires a separately built CEF host, followed by a Studio rebuild:

```sh
pnpm setup:chromium
pnpm build
```

Building the CEF host requires CMake and a native C++ toolchain. Ordinary Go targets support `CGO_ENABLED=0`; this separate host has additional build dependencies. See the [Studio guide](examples/studio/README.md) and [Chromium plugin](omniui/plugins/chromium/README.md).

## Choose your interface

| Approach | Entry point | Use case |
| --- | --- | --- |
| **Native Go content** | `Options.GoWindow` + `baseui` | Write controls, layout, and interactions in Go. |
| **Web main window** | `Options.Assets` + `Options.Window` | Host frontend assets and call Go through OmniWeb. |
| **Embedded WebView** | `omniwindow/host.WebViewOptions` | Place a real WKWebView inside a Go layout. |
| **Standalone Web app** | OmniWeb project template | Combine TanStack Start, React, and TypeScript with Go services. |

The browser template generates a browser application; the go and webview templates generate desktop applications. Native window support and the Web protocol evolve independently. See the [OmniWeb guide](docs/omniweb.md).

## Platform support

See the [current capability matrix](docs/status.md) for platform, control, transport,
packaging and validation status. This is the single current summary; historical
compatibility records do not override it. Start a project with the [application guide](docs/getting-started.md). Experimental
iOS/Android Go builds have a separate [mobile guide](docs/mobile.md).

## Project layout

```text
omnigo/                 Application entry points, windows, services, registrations
├── omniwindow/         Platform hosts, windows, clipboard, and metrics
├── omniui/baseui/      Go controls, layout, themes, input, and rendering
├── omniui/plugins/     Optional feature plugins
├── omniweb/            Web protocol, asset hosting, and TypeScript client
├── internal/           Framework implementation details
│   ├── apphost/        Application HTTP lifetime and instance handoff
│   ├── codegen/        Generated contract file publication
│   ├── runtime/        Lifecycle, dispatch, events, RPC, and downloads
│   ├── text/rope/      Immutable text storage
│   └── scaffold/       Project templates
├── tests/architecture/ Repository dependency checks
├── cmd/                Distributable application CLI commands
├── tools/cmd/          Repository development, audits, and native probes
├── scripts/            Shell checks and platform-specific CI adapters
├── docs/compatibility/ Reference inventories and capability audit evidence
├── i18n/               Language catalogs and message formatting
└── examples/           Runnable examples
    └── studio/         Developer showcase application
```

## Documentation and development

- [Architecture and naming](docs/architecture.md) · Responsibilities, dependency boundaries, and API migration.
- [Repository tools](tools/README.md) · Development commands, audits, and validation probes.
- [Go controls](omniui/baseui/README.md) · Usage and current limitations.
- [LiquidClass](omniui/plugins/liquidclass/README.md) · Native Go controls in Liquid UI Kit's Frosted style. Try 65 catalog entries and 25 OmniGo examples in the [gallery](examples/liquidclass-gallery).
- [Glass controls](omniui/baseui/glass/README.md) · The original translucent Go controls with refractive lenses.
- [Cera UI](omniui/ceraui/README.md) · 82 ceramic-style Go components, five glazes and a [native gallery](examples/ceraui-gallery).
- [Plugin directory](omniui/plugins/README.md) · Optional plugins and implementation status.
- [Performance](docs/performance.md) · Measurement methodology and benchmark evidence.
- [Studio](examples/studio/README.md) · Running, packaging, and exploring demos.

The linked detailed guides are primarily in Chinese.

```sh
sh scripts/check.sh
```

The checks cover Go tests, vet, race detection, TypeScript SDK tests, and CGO-disabled builds for six desktop targets. Follow the [repository rules](AGENTS.md), validate interactions with deterministic events and explicit clocks, and support performance claims with equivalent workloads.

## License

OmniGo is distributed under the [MIT License](LICENSE). Keep its copyright and permission notice with copies and substantial portions of the framework. Third-party code, assets and fonts retain their own terms.

The light and dark illustrations are actual Go-rendered output from [`examples/control-showcase`](examples/control-showcase). Third-party component, font, and asset licenses and attribution remain in their respective directories. See the [distribution notices](examples/studio/THIRD_PARTY_NOTICES.md).
