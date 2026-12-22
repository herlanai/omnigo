//go:build ((linux && !android && !omnigo_webkitgtk) || (windows && !omnigo_webview2)) && (amd64 || arm64)

package host

func enableDesktopPages(w *softwareWindow) {}
