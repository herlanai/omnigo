# Shaped paragraphs

Use an application-owned, trusted outline font. Keep the shaper on one
goroutine and reuse the resulting paragraph until the content, width, scale,
paragraph direction, color or font changes.

```go
shaper, err := typeset.New(primaryTTF, fallbackTTF)
if err != nil { return nil, err }
p, err := shaper.Layout(text, typeset.Options{
    Width: 420, Size: 18, Scale: 2, Language: "ar", RTL: true,
    Color: color.NRGBA{R: 26, G: 26, B: 28, A: 255},
})
if err != nil { return nil, err }
return p.Element("paragraph"), nil
```

The renderer uses go-text/typesetting for script, font and bidi runs,
OpenType shaping and line breaking. It paints outlines to a bounded CPU
bitmap. Supply an opaque color for normal text. Check `MissingGlyphs` for
font coverage. Bitmap-only emoji and SVG color layers are unsupported.
`Clusters` exposes visual positions and logical rune ranges. `HitTest` returns
a shaping-cluster boundary, which may cover multiple letters in a ligature.

## Editable text

Install a shaper once on the UI goroutine, before mounting the control.
Use a font covering each script, including Arabic joining forms and marks
when needed. Configured variants can share the same fallback families.

```go
regular, err := typeset.New(regularTTF, fallbackTTF)
if err != nil { return err }
bold, err := typeset.New(boldTTF, fallbackTTF)
if err != nil { return err }
regular.SetEditorStyle(ui.TextFormat{Bold: true}, bold)
buffer.SetEditorShaper(regular)
```

`Input`, `Textarea`, `CodeEditor` and `RichTextEditor` use the resulting
outlines and advances for drawing, selection, visual navigation and native
IME geometry. Each directional and style run is rasterized at 2 pixels per
logical pixel. The editor resolves run order and grapheme boundaries. It
divides a ligature's advance across logical characters before grouping
graphemes. Missing glyphs, missing style variants and oversized runs use
the control font. For editable runs the limits are 64 KiB of text,
16,384 pixels wide and 2 million mask pixels. Call `SetEditorShaper` again
after changing style mappings. Passing nil releases the layout cache.

```sh
OMNIGO_TEST_EDITOR_FONT=/System/Library/Fonts/Supplemental/Arial.ttf \
  CGO_ENABLED=0 go test -count=1 -v ./omniui/plugins/typeset
```

The optional test compares Arabic joining with individual glyph advances
and exercises pointer geometry, visual navigation and a rendered code editor.
