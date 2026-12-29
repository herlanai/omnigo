# Native Markdown

Import `github.com/herlanai/omnigo/omniui/plugins/markdown`.

`State.View(id, source, Options)` parses CommonMark/GFM with optional Goldmark and composes Go controls. Importing baseui alone does not link the parser. Source is limited to 1 MiB; AST depth and node count are bounded. State belongs to the UI goroutine.

Supported: headings, bold/italic/strike/inline code, wrapped paragraphs, nested lists, read-only native task checkboxes, quotes, GitHub Note/Tip/Important/Warning/Caution alerts, fenced/indented code, aligned tables, reference/autolinks, footnotes and literal HTML. Table columns keep equal widths across rows, with Markdown left/center/right alignment and header styling. Link activation invokes the application's callback after scheme validation. Raw HTML is displayed, never executed.

Body defaults to 14 DIP, 1.5 line height and 0.75 em block spacing. Heading sizes follow the reference's compact reading hierarchy. `Options.FontSize`, `LineHeight` and `BlockSpacing` customize layout. `WrapCode` switches between horizontal scrolling and wrapping without changing the copy payload. Fenced blocks support Go and lightweight token coloring for common language tags such as Python, TypeScript, shell and SQL. Unknown tags remain plain text. Code indentation uses four-column tab stops. The normal text and code layouts share font fallback, DPI scaling, measurements and hit testing.

```go
var state markdown.State // retain per document on the UI goroutine
view, err := state.View("document", source, markdown.Options{
    WrapCode: true,
    OnLink: openLink,
    OnCopyCode: copyText,
})
```

`Options.Image(id, destination, title, alt)` optionally supplies an application-owned element for a standalone image paragraph. Return nil to keep the alt-text placeholder. Unsafe destinations are rejected before this callback. No remote fetch is performed; load/cache images outside the UI goroutine and remount when ready. Mixed inline images still use placeholders.

Unchanged source reuses the AST. When input grows at the end, a conservative
prefix of paragraphs, ATX headings and closed code fences can be reused. Parsing
resumes at the first ambiguous block. Replacing earlier text triggers a full
parse. Reusable controls are bounded to 2,048 top-level blocks and disabled
when callbacks or custom assets might retain stale state. Cross-block selection,
automatic image loading, inline images, syntax healing and full typography
remain outside this path. The capability audit remains partial.

Goldmark's MIT license is preserved in LICENSE.goldmark. Tests cover source changes, limits, links, original-byte code copy, table geometry, alerts, image callbacks, task semantics and light/dark layout. Studio provides a resizable live source/preview split, heading links, append, code wrap, copy Markdown and reset controls.

`Options.CopyIcon` 可传入 `baseui.IconSource`，使代码块使用图标复制按钮和 Copy 提示；未设置时保留默认文字动作。复制回调仍收到原始代码字节，不受显示样式影响。

## Footnote navigation

Keep one `State` per document. Activating a footnote reference scrolls to its
backlink on the next build. The return action selects that same reference,
even when several references occur in one wrapped paragraph. Use Left and
Right to choose among links, Home or End to reach an edge, and Enter to follow.
The enclosing scroll area reveals the selected fragment. Local footnote jumps
work without `Options.OnLink`. Ordinary links still use the application callback.
A changed document or a different root ID discards pending navigation.
