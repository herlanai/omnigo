# Immutable text storage

`Text` is a Go persistent UTF-8 chunk tree with byte/rune/UTF-16/newline summaries. `New`, `Replace`, `Slice`, `Chunks`, line queries, forward/reverse line iteration, and UTF-16/rune conversions operate on immutable versions. `Same` tests version identity; versions may be read from concurrent goroutines. Chunks are at most 2 KiB; unchanged tree branches are shared. Invalid UTF-8 is normalized to U+FFFD; replacements round byte offsets down to rune boundaries, and UTF-16 offsets inside a surrogate pair round down.

`baseui.TextBuffer` keeps these versions in undo/redo history and exposes `Snapshot()`. IME composition remains separate until commit. Rendering and callers that request the entire string can still materialize it after an edit.

The initial tree is built in one pass over the chunks. Untouched contiguous subtrees can share a span of the immutable source string. A small slice may therefore retain a larger source allocation. UTF-16 indexes are published lazily for concurrent readers.

`Text.WriteTo` and `baseui.TextSnapshot.WriteTo` stream the snapshot with its original line endings. A destination implementing `io.StringWriter` receives contiguous spans directly. Byte-only writers use at most 32 KiB of scratch storage. For many small edits, wrap an unbuffered file in `bufio.Writer` and check both the write and flush errors. Short writes stop traversal and preserve the number of bytes accepted.

Studio **Text snapshots** exercises editing, save/restore, undo/redo, a 1,000-line document and byte/rune/UTF-16/line coordinates. Tests compare 1,200 deterministic Unicode edits with strings, retain and concurrently read versions, validate tree summaries, and cover bounds, line endings and chunk boundaries. The reference uses a different tree structure; no implementation bodies were copied.
