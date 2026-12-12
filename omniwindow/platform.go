package omniwindow

import "runtime"

type PlatformSupport struct {
	OS           string `json:"os"`
	Arch         string `json:"arch"`
	CoreBuild    bool   `json:"coreBuild"`
	NativeWindow string `json:"nativeWindow"`
	WebView      string `json:"webView"`
	Evidence     string `json:"evidence"`
}

// Platform describes implemented drivers, not just accepted GOOS/GOARCH values.
func Platform(goos, goarch string) PlatformSupport {
	p := PlatformSupport{OS: goos, Arch: goarch, NativeWindow: "unavailable", WebView: "unavailable", Evidence: "No native window host"}
	if goarch != "amd64" && goarch != "arm64" {
		return p
	}
	switch goos {
	case "darwin":
		p.CoreBuild = true
		p.NativeWindow = "experimental-cocoa"
		p.WebView = "experimental-wkwebview"
		p.Evidence = "Cross-build only; native Intel machine not yet verified"
		if goarch == "arm64" {
			p.Evidence = "AppKit/WKWebView/native RPC and NSTextInputClient/NSAccessibility probes passed on arm64; manual VoiceOver and full input-source coverage pending"
		}
	case "windows":
		p.CoreBuild = true
		p.NativeWindow = "experimental-win32-software"
		p.Evidence = "Win32 GoWindow, input and resize probes passed on Windows 11 ARM64 in Parallels"
		if goarch == "amd64" {
			p.Evidence += " under x64 emulation. Native x64 hardware pending"
		}
		if experimentalWebView2 {
			p.WebView = "experimental-webview2"
			p.Evidence += ". WebView2 page and native RPC probes passed in the same environment. Matching loader and runtime required"
		} else {
			p.Evidence += ". Web main windows require omnigo_webview2"
		}
	case "linux":
		p.CoreBuild = true
		p.NativeWindow = "experimental-x11-software"
		p.Evidence = "Experimental X11 GoWindow host. Web main windows require omnigo_webkitgtk"
		if goarch == "arm64" {
			p.Evidence += ". Window lifecycle and editor probes passed under Xvfb"
		}
		if experimentalWebKitGTK {
			p.WebView = "experimental-webkitgtk6"
			p.Evidence = "Opt-in GTK4/WebKitGTK 6 Web main window; runtime libraries/display required; native validation pending; mixed Web and Go windows and desktop services unsupported"
		}
	}
	return p
}
func CurrentPlatform() PlatformSupport { return Platform(runtime.GOOS, runtime.GOARCH) }
func Platforms() []PlatformSupport {
	var out []PlatformSupport
	for _, os := range []string{"darwin", "windows", "linux"} {
		for _, arch := range []string{"amd64", "arm64"} {
			out = append(out, Platform(os, arch))
		}
	}
	return out
}
