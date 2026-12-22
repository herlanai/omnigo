# Optional iOS and Android services

Create a page in the mobile factory, keep it across builds and close it with
the application. Use the current `omni mobile build` command. The Android
build adds the Activity companion in a secondary DEX file. A bare gomobile
build lacks this companion.

```go
page, err := mobilekit.NewPage(markup)
if err != nil {
    return omnigo.MobileContent{View: func() *ui.Element {
        return ui.Text("message", err.Error())
    }}
}
return omnigo.MobileContent{
    Close: page.Close,
    View: func() *ui.Element {
        return ui.Column("root", ui.WebView("page", page.State()).Height(220))
    },
}
```

Pass trusted, app-owned HTML up to 4 MiB. iOS uses a WKWebView with a
nonpersistent data store and can fetch resources. Android uses the system
WebView in a clipped child window. Android disables JavaScript, file and
content access, network loads and document-initiated navigation. Neither
adapter exposes an application script bridge. The native views preserve
their loaded page when hidden. Overlapping Go popups and WebView input focus
need application-specific testing.

Only the mobile UI event goroutine may call page methods. A worker can wait
on `page.Loaded()` for the single initial result. Closing before load returns
`ErrClosed`. A load callback does not establish visibility. The integration
probe also checks the page's color in the composed screen image.

## Device capabilities

- `Power()` returns level in percent, charging and power-saving state. An
  unknown percentage is -1. The iOS simulator reported this value.
- `KeepScreenOn(true)` suppresses idle sleep during a foreground operation.
  Call it with false on completion. This setting applies to the application
  window and does not grant background execution time.
- `SelectionFeedback()` requests a selection haptic.
- `CopyText(text)` writes to the clipboard. `ShareText(text)` requests the OS
  share sheet for up to 128 KiB of UTF-8 text. Request these actions only
  after a user gesture. A successful dispatch does not confirm delivery or a
  physical haptic. Android dispatches to the Activity asynchronously.

Desktop calls return `ErrUnsupported`. See the [integration example](../../../examples/mobile-integration)
and [native validation](../../../docs/native-acceptance-2026-12-23.md).
