# LSP client

This optional Go package connects an OmniGo editor to a Language Server
Protocol 3.17 server over stdio or a caller-supplied full-duplex transport.
It uses UTF-16 protocol positions, immutable text snapshots and explicit
cancellation. It does not install servers or open workspace files.

## Lifetime and thread ownership

Keep the editor on the UI goroutine. Capture the snapshot and selection
there, then perform the protocol exchange on a worker. Use an explicit
trusted executable and workspace. An LSP server can run project tools with
the application's privileges.

```go
// UI
snapshot := editor.Text.Snapshot()
_, caret := editor.Text.Selection()

// Worker. sessionCtx stays live until the workspace closes.
client, err := lsp.Start(sessionCtx, rootURI, clangdPath, "--background-index=false")
if err != nil { return err }
defer client.Close()
doc, err := client.OpenDocument(ctx, fileURI, "cpp", snapshot)
if err != nil { return err }
response, err := client.Complete(ctx, doc, caret)
if err != nil { return err }
```

Keep the client and its latest document handle in the workspace service.
For a remote transport, use `lsp.Connect(sessionCtx, conn, rootURI)`. Closing
the supplied connection must interrupt reads and writes. Before leaving
the service, call `CloseDocument` and `Shutdown` with a bounded cleanup
context. `Close` interrupts requests and waits for the process or transport.

## Editor integration

On the UI goroutine, process each completion response once. Keep the
completion state and items between mounts. A single accepted completion
applies both its replacement and additional edits such as imports.

```go
var completion ui.CompletionState
items := lsp.BindCompletions(&completion, editor, response)
popup := ui.CompletionPopup("complete", "source/input", localCaretRect,
    &completion, editor.Text, items, onAccepted).ReadOnly(readOnly)
```

The popup uses a rectangle relative to the editor input. `CompletionMenu`
also accepts the returned items. Applications can call `Completion.Apply`
directly for keyboard acceptance. Guard programmatic operations against
read-only state and use a single collapsed caret. Stale snapshots, moved
carets and active IME composition block application.

1. Capture `change := doc.Capture(editor.Text)` on the UI goroutine after
   a committed edit. Send `next, err := client.Sync(ctx, change)` on a
   worker. Advance the handle only on success. Serialize updates per URI.
   A skipped version, undo or batch falls back to a full replacement.
2. Run `Hover`, `Definition`, `References`, `Complete`, `Format` or `Rename`
   on workers. The query position counts runes. Convert protocol positions
   with `Document.Offset` and `Document.Position`. These reject invalid
   UTF-16 boundaries, including the middle of a surrogate pair or CRLF.
3. Display results only while the editor snapshot still matches. Use
   `editor.ApplyEdits(doc.Snapshot, edits)` for formatting and rename.
   The single-document `Rename` rejects changes to other files with
   `ErrWorkspace`. No returned URI or command is opened.
4. Select on `client.Updates()` and `client.Done()`. Each update signals
   that diagnostics may have changed for any open document. Obtain
   `client.Diagnostics(doc)` and pass the result to
   `CodeEditorOptions.Diagnostics` on the UI. Old versioned reports are
   discarded. Unversioned reports have no reliable freshness guarantee.

## Renaming across open documents

Pass the current handles of the approved documents to the worker. The server
can return either `changes` or versioned `documentChanges`. An unlisted URI,
a resource operation, repeated target or annotated edit rejects the response.

```go
// Worker
plan, err := client.RenameWorkspace(ctx, source, at, "doubled", header)
if err != nil { return err }
// plan.Changes() returns an independent preview, ordered by URI.

// UI goroutine after application review
err = plan.Apply(map[string]*ui.CodeEditorState{
    source.URI: sourceEditor,
    header.URI: headerEditor,
})
```

Only supply writable editors. Serialize synchronization for these documents
through application of the plan. A stale document, invalid range, overlapping
edits, active composition or length limit prevents the entire batch. Changes
commit in memory before observers run. Each editor retains its own undo step.
Sync all changed buffers afterwards. Saving files remains an application action.

## Limits and validation

The client accepts messages up to 16 MiB and 128 concurrent requests. An
overloaded notification queue returns `ErrSync`. Use context deadlines for
individual requests. Cancellation sends `$/cancelRequest`. Server-initiated
requests are rejected. Snippets, filesystem operations, code actions, semantic
tokens and server-specific extensions are outside this implementation.

```sh
CGO_ENABLED=0 go test ./omniui/plugins/lsp
OMNIGO_TEST_CLANGD="$(xcrun --find clangd)" go test -count=1 -v ./omniui/plugins/lsp
```

The default tests use an in-memory peer. The second command also runs
the real clangd integration test on a Mac with the developer tools installed.
The protocol reference is the [LSP 3.17 specification](https://microsoft.github.io/language-server-protocol/specifications/lsp/3.17/specification/).

### Completion ranges

The client exposes the main replacement as `Completion.Item.Range` in rune
offsets. It accepts an explicit text edit, an insert/replace pair or a
completion list's default edit range. An explicit edit wins. For a valid
pair the client uses the replacement range, checking that the insertion is
a prefix and both ranges contain the request position. With a default range,
`textEditText` can supply a replacement including an empty string. Otherwise
the label supplies the text. The client honors per-item and default
`insertTextFormat` and disables unsupported snippets. Keep the items returned
by `BindCompletions` unchanged. The provider validates the original transaction
and the current caret before applying any edits.
