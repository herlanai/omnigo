# Terminal

Unix PTY transport and a native Go viewport are separate APIs. Read PTY output on a worker; dispatch `Screen.Feed` and UI updates through internal/runtime/dispatch. Close the PTY explicitly. `View` captures a screen snapshot; remount after changes. It never launches a shell implicitly.

The bounded screen handles split UTF-8/escape chunks, cursor movement, line/screen erasing, SGR colors, bold/italic/underline/inverse, alternate screen and resizing. Basic committed text and navigation keys are delivered through OnInput. Pass ViewOptions.ScrollState to show bounded scrollback with wheel/scrollbar navigation. Output follows the live tail until the user scrolls away; typing returns to the live screen. Custom painting visits only visible rows. The main screen and history reflow logical lines on resize; the alternate screen retains a fixed grid. ViewportCells reports cell dimensions from the outer /scroll viewport. The terminal owns its flat background and focus indication: active block/bar/underline cursor (DECSCUSR), inactive hollow cursor, with no generic form focus ring. Glyphs are positioned and clipped to their cells. Common box/block glyphs and Powerline branch U+E0A0 and separators U+E0B0–U+E0B3 are drawn geometrically; this does not supply all Nerd Font icons.

Chinese/fullwidth glyphs occupy two cells; combining accents, emoji modifiers, ZWJ continuations and regional pairs are retained across PTY chunks. This is bounded cluster handling, not a complete Unicode grapheme segmentation engine.

Remaining: complex-script grapheme segmentation, complete VT modes/margins/replies, search, mouse reporting, advanced key modes and Windows ConPTY. Opening Studio’s terminal plugin demo starts an interactive login shell in the user’s home directory via a PTY. It uses an absolute $SHELL, falling back to /bin/zsh on macOS or /bin/sh on Linux. OSC 0 and 2 update the window title. Resizing adjusts the PTY grid, and exiting the shell closes its demo window. The viewport connects scrollback, drag selection, clipboard and preedit, and closing the window cancels its session. Unsupported escape strings are ignored. This is a limited VT implementation, not xterm compatibility.


The omnicode consumer validates the macOS native event path with an interactive
login shell: PTY size across repeated frames and native resizing, blank-viewport
focus, long-history wheel scrolling, input after an NSMenu cancellation, Ctrl+C,
and Chinese preedit/commit. Pixel tests cover light/dark, 1×/2×, active/inactive
cursor shapes and the absence of a generic form outline. This does not establish
complete MyGo/Ghostty protocol parity or native support on other platforms.
