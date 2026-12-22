# Third-party notices

Studio is an original implementation. The reference project is read only and is not linked or vendored.

The native experimental host links github.com/ebitengine/purego (Apache-2.0). Go text rasterization uses golang.org/x/image, golang.org/x/text and the Go fonts distributed with x/image (BSD-style and font-specific licenses). The Go standard library is BSD-3-Clause.

The directory application uses React, TanStack Start/Router, Radix Slot, class-variance-authority, clsx, tailwind-merge, Tailwind CSS and Lucide. The package lock records exact versions. Their license files are included in the packaged Resources/licenses directory where distributed by the dependencies. Build tooling includes Vite, TypeScript and their transitive packages; the bundle preserves generated license comments.

See individual license files for copyright holders and full terms. The default shadcn-compatible Button/Input source originated in this repository's OmniWeb template, not in the reference project's controls.

Optional plugins additionally use coder/websocket (ISC), creack/pty (MIT), and github.com/liustack/sqlite v0.1.7 (MIT; the bundled SQLite engine is public domain). Complete collected license texts are preserved under `omniui/plugins/licenses`. The reference Golet repository is not imported or copied into these plugins.

The native Go icon demo embeds official lucide-static 1.71.0 SVGs (ISC, with Feather-derived MIT attribution). The complete asset license is preserved at `omniui/icon/lucide/LICENSE` and packaged as `lucide-static-1.71.0-LICENSE`. Native SVG rasterization uses srwiley/oksvg and srwiley/rasterx (BSD-3-Clause); module licenses are included in the packaged license directory.

## Golet Chromium port

The optional Chromium plugin, native host, assistant, setup tooling and new-tab
assets are directly ported from Golet by HyperparameterSI at the user's request.
The original copyright notice and MIT license are in
`omniui/plugins/chromium/LICENSE.golet` in the source tree and
`licenses/golet-chromium-port-LICENSE.golet` in Studio bundles.
CEF binaries retain their own LICENSE.txt and CREDITS.html; see the optional
runtime bundle's Resources directory.

## Inter 4.1

The native Go controls embed Inter Regular, Medium, SemiBold, Bold, Italic and
BoldItalic, by Rasmus Andersson and contributors, under the SIL Open Font
License 1.1. Official static WOFF2 assets were losslessly decompressed to TTF;
no outlines or family names were changed. Source:
https://github.com/rsms/inter/tree/v4.1/docs/font-files

The complete license is in `omniui/baseui/fonts/inter/OFL.txt` and is copied to
packaged Studio resources as `licenses/inter-4.1-OFL.txt`.

## Noto Sans SC (OmniBrowser)

OmniBrowser embeds unmodified Noto Sans SC Regular and Bold OTF fonts from
https://github.com/notofonts/noto-cjk/tree/main/Sans/SubsetOTF/SC
under SIL Open Font License 1.1. The complete license and SHA-256 file records
are in `omniui/plugins/omnibrowser/render/fonts/`. Studio bundles include
`licenses/noto-sans-sc-OFL.txt`.

## SQLite ORM

The SQLite demo uses GORM v1.31.2 and its SQLite dialect v1.6.0 (MIT),
with jinzhu/inflection v1.0.0 and jinzhu/now v1.1.5 (MIT). The dialect
transitively imports mattn/go-sqlite3 v1.14.22 (MIT, bundled SQLite public-domain
notices); actual plugin connections use github.com/liustack/sqlite v0.1.7 (MIT).
Complete license texts are included under `omniui/plugins/licenses` and copied
into Studio bundles.

### Omni Motion

SoundFont synthesis uses [go-meltysynth](https://github.com/sinshu/go-meltysynth)
by Nobuaki Tanaka, under the MIT license. See the included license in `licenses`.

Builds with the optional [GeneralUser GS](https://github.com/mrbumpy409/GeneralUser-GS)
SoundFont include the work of S. Christian Collins. See
`licenses/GeneralUser-GS-LICENSE.txt` for the terms and the author's note
about the origins of some samples. FFmpeg is supplied by the user.
