# Distributing a desktop application

Generate a project with a released version accessible to your Go toolchain. For
example, to pin v0.1.17 and keep local paths out of go.mod, run

```sh
omni init --template go --name Notes --id com.example.notes \
  --module example.com/notes --framework-version v0.1.17 ./notes
cd notes
go mod tidy
omni doctor
omni build
omni package
```

Use `--framework /path/to/omnigo` instead of `--framework-version` to test a
local checkout. The local form uses a Go replace directive and copies the
checkout's go.sum when available to allow offline verification from a populated
module cache. The versioned form writes only the exact requirement. Init performs
no download. Use a compatible release for the template, APIs and licenses you
ship. Run `go mod tidy` and review notices before distributing.

The [build configuration](../internal/appbuild/README.md) selects the target
through `goos` and `goarch`. Check the executable path, icon, identity, numeric
version and license list in omnigo.json. Give every build a fresh
`bundle.destination`. A failed packaging step leaves the release unpublished.
A successful executable build and any effects of trusted `before` commands
remain. Avoid concurrent writers to a release directory.

## Open documents, URL schemes and resources

Add any of the three optional fields below to the existing `bundle` object in
`omnigo.json`. This example includes a directory and a single file.

```json
{
  "urlSchemes": ["example-notes"],
  "fileAssociations": [
    { "ext": ["note", "notebook"], "name": "Notes Document", "role": "Editor" },
    { "ext": ["md"], "name": "Markdown", "mimeType": "text/markdown", "role": "Viewer", "platforms": ["darwin", "linux"] }
  ],
  "resources": ["assets/templates", "defaults.json"]
}
```

Use a scheme without the colon and extensions without the leading dot. Schemes
and extensions are case insensitive and must be unique on each target. Each
association needs at least one extension. Omitting `platforms` or setting an
empty list includes it on all three desktop targets. Otherwise specify any
subset of `darwin`, `windows` and `linux` without repetitions. Two associations
can share an extension if their target sets are disjoint. Packaging validates
every declaration before filtering for the target.
The macOS role defaults to `Editor`. Set it to `Viewer`
for read-only formats. Registration makes the application a candidate to open
these targets. The operating system and the user determine the default handler.

Resources are data files. The packager walks the specified directories after
the build, retaining paths relative to the configuration directory. List only
files you intend to ship, including any hidden files under those directories.
It rejects links, absolute paths, parent traversal, duplicate paths, the reserved
top-level names `licenses` and `AppIcon.icns`, and roots containing the build
output or release destination. Empty directories are omitted. Windows also
rejects reserved device names, trailing spaces or dots, and `$` in paths.

| Package | Path of a bundled file | How the app receives an open request |
| --- | --- | --- |
| macOS | `Contents/Resources/assets/templates/basic.md` | `OnOpenFiles` receives the decoded paths from one native event. Then `OnOpenFile` and `OnOpenURL` receive individual paths and encoded non-file URLs in event order. |
| Windows | `$INSTDIR\resources\assets\templates\basic.md` | The per-user install registers Open With candidates and protocol capabilities. An existing protocol handler is preserved. The selected target arrives as a process argument. |
| Linux | `/usr/share/<lowercase-id>/resources/assets/templates/basic.md` | The desktop entry passes files with `%F` or URLs with `%U` when schemes are present. A missing MIME type defaults to `application/x-<lowercase-id>-<first-extension>`. |

Resolve bundled data from the installation path, independently of the working
directory. Treat open requests as external input. Check the format and scheme
before performing actions. On macOS keep callbacks short and move file I/O to
a worker. On Windows and Linux inspect initial arguments and handle later
launches through `SingleInstanceOptions.OnLaunch` if using a single instance.
Test a cold launch and a second request while the packaged app is running.

On macOS these callbacks run on the UI goroutine for Go and Web main windows.
Use either the batch callback or the per-file callback to open documents.
Registering both delivers each file through both callbacks. The batch slice
is application-owned. A URL-only event has no file batch. The system may
deliver a group of requests as separate events.

For a native desktop application that only needs a Go main window,
`"goOnly": true` at the top level of `omnigo.json` removes the Web host from
the root API. The Go desktop template sets it automatically. Disable it before
adding root Web APIs. The separate `"strip": true` setting omits debug symbols. See
[build profiles](../internal/appbuild/README.md) for the trade-offs.

## macOS

On a Mac, the default creates an ad-hoc signed .app with the ICNS icon and a
verified DMG with an Applications shortcut. Use that output for local tests.
When `--sign` specifies a Developer ID, the CLI checks the exact signing identity against valid code-signing identities before running build hooks. An absent or ambiguous identity stops the release. When notarization is requested, the CLI also checks for notarytool and stapler. These checks do not authenticate the profile or submit anything.
For a Developer ID build, select a signing identity in your keychain with
`--sign`. This requests a secure timestamp and enables the hardened runtime for
the app. The following additional option **uploads the app and DMG to Apple**
using an existing notarytool keychain profile.

```sh
omni package --sign 'Developer ID Application: Your Company (TEAMID)' \
  --notary-profile release
```

The tool waits for each submission, staples and validates the ticket and
rechecks the signature before publishing the release directory. Omitting
`--notary-profile` skips notarization. Project configuration cannot enable these
options. Review [Apple's notarization guidance](https://developer.apple.com/documentation/security/notarizing-macos-software-before-distribution)
and test a downloaded build on a clean Mac. Nested runtimes such as CEF require
their own bundling and signing steps.

## Windows

Set `goos` to `windows` and use an output such as `build/app.exe`. Install the
[NSIS compiler](https://nsis.sourceforge.io/Docs/Chapter4.html) on the build host
and place `makensis` on PATH. For WebView projects set `bundle.webView2Loader` to
a matching WebView2Loader.dll and include its licenses. Install WebView2 Runtime
on the destination. For dev, put the DLL beside the configured executable too.

`omni package` validates the PE payload architecture and creates a per-user
installer. By default the files are unsigned. On a configured Windows signing
host, `omni package --windows-cert THUMBPRINT` uses the certificate's 40-digit
hexadecimal thumbprint and SignTool to sign and verify the staged app and setup
executable. This option does not timestamp the signatures.

Setup installs under the current user's LocalAppData/Programs using the bundle
ID. It creates a Start menu shortcut and registers removal in Installed apps.
Close the app before removing it. Uninstall deletes individual managed files
and leaves unrelated directory contents alone. Validate installation, launch,
upgrade and removal on a matching Windows machine.

On Windows `omni dev` starts a private sibling executable suspended, attaches
it to a [Job Object](https://learn.microsoft.com/en-us/windows/win32/procthread/job-objects),
then resumes it. Failed builds leave the running copy alone. A successful
rebuild stops the job before starting the replacement. Job termination can
discard unsaved state. Use development data.

## Linux

Set `goos` to `linux` and optionally provide a PNG via `bundle.linuxIcon`.
`omni package` writes a [Debian binary package](https://manpages.debian.org/bookworm/dpkg-dev/deb.5.en.html)
directly with Go. The lowercased bundle ID names the package and executable.
The package manager owns the executable, desktop entry, icon and license files.
For an amd64 build of the example above, run the following on a Debian-family
test host with the required repositories.

```sh
dpkg-deb --info ./releases/0.1.0/com.example.notes_0.1.0_amd64.deb
sudo apt install ./releases/0.1.0/com.example.notes_0.1.0_amd64.deb
/usr/bin/com.example.notes
sudo apt remove com.example.notes
```

Go control windows require an X11 display. WebView projects require GTK 4 and
WebKitGTK 6. Check your target distribution for availability. Removal leaves
per-user application data in place.

## Desktop dialog dependencies

Windows and Linux Go and WebView hosts expose worker-facing open, save and
message dialogs in independent windows. Windows uses system file dialogs and
MessageBox with OK or OK/Cancel. Linux uses an optional `zenity` executable on
PATH for single-file, single-directory and one- or two-button dialogs. Install
it separately if the application uses those features. Both accept extension
filters. Named parents, checkbox/destructive alerts and MIME filters return
`host.ErrUnsupported`. Windows supports multiple files. Linux supports a custom
file action label. Always handle errors and cancellation before using a path.

Test dialogs, keyboard input and closing during an operation on each target.
Compiling a foreign target or inspecting an archive only checks the build.

For self-managed releases, see the [signed updater guide](../omniui/plugins/updater/README.md#signed-delta-releases)
for delta generation, verification, supervised restart and interrupted-install
recovery. Keep package-manager-owned executables under package manager control.
