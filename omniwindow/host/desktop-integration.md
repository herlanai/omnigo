# Embedded pages and accessibility on Windows and Linux

The Go window owns the event loop, control tree and native page lifetimes.
Use `omnigo.Options.GoWindow` with `ContentWindowOptions.WebView` for a single
page or `WebViews` for more. The single page initializes first. Each state
belongs in one `ui.WebView` at a time. Create additional pages from UI callbacks
after window creation with `env.NewWebView`.

## Runtime requirements

| Platform | Build tag for pages | Runtime |
| --- | --- | --- |
| Windows amd64, arm64 | `omnigo_webview2` | WebView2 Evergreen Runtime and the matching architecture of Microsoft's WebView2Loader.dll beside the executable |
| Linux amd64, arm64 | `omnigo_webkitgtk` | X11 display, GTK4 with the X11 backend, WebKitGTK 6, JavaScriptCoreGTK 6, GLib, GIO, GObject, X11 and Xext with the Shape extension |

Use `CGO_ENABLED=0` for either desktop. Ordinary Go windows and accessibility
work without these tags. Page creation on an untagged host returns an error
matching `host.ErrUnsupported`. Missing libraries or a failed native setup
return an error. WebView2 setup is asynchronous, so initialization errors can
also reach the host's Run result.

On Linux, use a session supporting WebKit's sandbox. The loader checks for
explicitly disabled user and mount namespaces before loading WebKit.
A missing optional sysctl is allowed. This check cannot predict every denial
by a chroot, container, seccomp filter or host policy. A rejected helper launch
can still cause a fatal WebKit error. The host leaves the sandbox enabled.
The Linux path embeds the [GDK X11 surface](https://docs.gtk.org/gdk4-x11/method.X11Surface.get_xid.html)
under the Go window. A Wayland session requires a working XWayland display.

## Use in a Go window

The example uses `github.com/herlanai/omnigo`, its `omniui/baseui` package
as `ui` and `omniwindow/host` as `host`.

```go
func makeWindow(env omnigo.WindowEnvironment) (omnigo.ContentWindowOptions, error) {
    var state *ui.WebViewState
    var page host.EmbeddedPage
    return omnigo.ContentWindowOptions{
        Title: "Notes", Width: 800, Height: 540,
        WebView: &host.WebViewOptions{
            HTML: "<!doctype html><title>Notes</title><p>Document</p>",
            OnStateReady: func(s *ui.WebViewState) { state = s },
            OnReady: func(p host.WebPage) { page, _ = p.(host.EmbeddedPage) },
        },
        View: func() *ui.Element {
            if state == nil {
                return ui.Text("loading", "Loading…")
            }
            return ui.Column("root",
                ui.Button("reload", "Reload", func() {
                    if page != nil { page.Reload() }
                }),
                ui.WebView("document", state).Height(400),
            ).Padding(16).Gap(8)
        },
    }, nil
}
```

- Keep page methods and changes to the control tree on the UI goroutine.
  `OnReady` means the native controller exists. The initial document may still
  be loading. `Navigation()` reads the engine state. WebView2 reports coarse
  progress while WebKitGTK can report an estimate.
- `LoadURL` accepts absolute HTTP and HTTPS URLs without user credentials.
  `LoadHTML` accepts inline HTML. The host rejects new-window navigation
  and does not grant embedded pages the Web main window's RPC bridge.
  Pages may share runtime data. Windows uses an embedded profile separate
  from the main shell profile. Use trusted application scripts with `Evaluate`
  and treat returned JSON-compatible data as untrusted.
- Back, forward, reload, stop, focus and zoom use the native controller.
  Zoom accepts 0.5 through 2. Each page permits 128 outstanding evaluations.
  A destroyed page completes pending callbacks with an error exactly once.
  A late native reply cannot complete a canceled request again. Detaching a
  page from the layout hides it. Call `Destroy` for permanent removal.
  The window destroys all its remaining pages during closure.
- Win32 child regions and X11 Shape regions intersect the page with its clip
  and subtract rectangular overlays. Fully covered or non-interactive pages
  are hidden and cannot request focus. Transformed masks, translucent blending
  and arbitrary overlap between native pages remain unsupported.

## System accessibility

UIA and AT-SPI export the Go controls' semantic tree. Each window publishes an
immutable snapshot. A removed element gets a new system identity if its Go ID
reappears in a later snapshot. External actions run on the owning UI thread,
recheck identity and disabled state, and use the Surface's control operations.
Masked inputs publish masked text. Closing a window invalidates outstanding
objects and releases references to the UI.

Windows registers a [server-side UI Automation provider](https://learn.microsoft.com/en-us/windows/win32/winauto/uiauto-serversideprovider)
on demand through WM_GETOBJECT. It provides fragment navigation, screen
bounds, hit testing, focus and applicable Invoke, Toggle and Value patterns.
It raises structure, focus and selected property notifications. TextPattern,
RangeValue and the complete set of control-specific UIA patterns are pending.

Linux uses the [AT-SPI D-Bus interfaces](https://github.com/GNOME/at-spi2-core/tree/main/xml).
A session bus, the accessibility bus and the registry are required. Each Go
window registers a separate application root. An absent session bus,
`NO_AT_BRIDGE=1` or a failed registration leaves the window usable without
AT-SPI. The server supports tree and cache queries, action dispatch, component
geometry, text reads, one selection, caret placement and whole-field replacement.
It emits changes for children, state, text, selection and focus. Complete
EditableText operations, text boundary and glyph geometry queries, and table
interfaces remain open. The Go accessibility tree does not merge the embedded
DOM into its own nodes.

## Measurements

The [performance investigation playbook](https://github.com/cursor/plugins/blob/main/pstack/skills/poteto-mode/playbooks/perf-issue.md)
guided measurements of repeated work. These microbenchmarks isolate host
bookkeeping with 256 mounted buttons. They exclude OS rendering, the engine
and assistive clients. The comparison used Go 1.26.6 on an Apple M2 Max,
darwin/arm64, five 200 ms runs per case with the same workload.

```sh
CGO_ENABLED=0 go test ./omniwindow/host -run '^$' -bench '^BenchmarkDesktop' \
  -count=5 -benchtime=200ms -benchmem -json
```

| Median ns/op | Before integration | With integration |
| --- | ---: | ---: |
| Collect all accessibility entries into a reusable slice | 10,406 | 10,465 |
| Check an unchanged published revision | — | 4.370 |
| Dispatch an empty animation hook | 5.278 | 5.393 |

The full traversal and empty hook showed small increases. Each case reported
zero allocations per operation after rounding. No end-to-end speedup is
established. Stable revisions skip tree traversal. Text buffers still require
inspection because their content and selection may change independently.
Unchanged layout, scale, clip and overlays skip native page placement. GLib's
[main context descriptors](https://docs.gtk.org/glib/method.MainContext.query.html)
share a blocking poll with the X11 connection and UI wake pipe. WebKit and
WebView2 callbacks use a bounded set of process-wide entry points.

## Reproduce native checks

Run each host probe in a separate process. Run allows one application per
process. The native probes open windows, use CPU painting for the Go controls
and exercise the real OS APIs. The Web shell probe starts a short-lived
loopback server.

Linux under an X11 session with D-Bus and AT-SPI available, as an ordinary user:

```sh
export OMNIGO_DESKTOP_PROBE=1 CGO_ENABLED=0
go test -tags omnigo_webkitgtk ./omniwindow/host -count=1 -timeout 60s -v \
  -run '^(TestCheckWebKitNamespaces|TestEmbeddedDesktopNative)$'
go test ./omniwindow/host -count=1 -timeout 50s -v \
  -run '^(TestATSPI.*|TestDesktopAccessibilityNative)$'
go run -tags omnigo_webkitgtk ./examples/webview-smoke
```

Windows PowerShell, with the loader already placed in the output directory:

```powershell
$env:OMNIGO_DESKTOP_PROBE = "1"
$env:CGO_ENABLED = "0"
go test -c -tags omnigo_webview2 -o hostcheck.exe ./omniwindow/host
.\hostcheck.exe -test.v -test.timeout 60s -test.run '^TestEmbeddedDesktopNative$'
.\hostcheck.exe -test.v -test.timeout 50s -test.run '^(TestAutomationCallbackLayout|TestDesktopAccessibilityNative)$'
go build -tags omnigo_webview2 -o webcheck.exe ./examples/webview-smoke
.\webcheck.exe
```

Windows 11 ARM64 and Debian ARM64 virtual machines passed the probes for
two native children with distinct DOM results, cancellation during destruction,
and a separate Web main window with a JavaScript Unicode HTTP round trip.
The Linux run used Xvfb and an enabled WebKit sandbox. The Windows UIA client
and a separate Linux D-Bus client discovered the controls, checked geometry,
activated one button, rejected disabled activation, focused a field and
verified a mixed English and Chinese text update. The Linux client selected
the two Chinese characters and read back their offsets. The Windows probe also
called the floating-point hit-test entry point through its native calling convention.

A separate Go module built a Go window with two initial pages, an input and
dynamic page creation for all six desktop targets using local source replacement.
The x64 binaries also passed the embedded page and UIA tests in Windows 11's
x64 compatibility mode on ARM64. Linux amd64 has cross-build evidence only.
These tests leave physical
screen-reader navigation with Narrator, NVDA and Orca, native Wayland, mixed
DPI interactions, and combined GPU/page presentation for further validation.
