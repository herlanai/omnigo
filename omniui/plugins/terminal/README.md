# Terminal

The PTY transport and Go viewport are separate APIs. Read output on a worker and dispatch `Screen.Feed` and viewport changes to the UI goroutine. Close the session explicitly. `View` captures a screen snapshot. Remount after changes. Start requires an explicit command.

On Windows amd64 and arm64 the backend uses [ConPTY](https://learn.microsoft.com/en-us/windows/console/creating-a-pseudoconsole-session)
through the existing x/sys/windows dependency. It requires Windows 10 version
1809 or later with the pseudoconsole API available. Missing entry points return
`ErrUnsupported`. An explicit interactive shell can be started with
`terminal.Start(ctx, terminal.Options{Command: "cmd.exe", Args: []string{"/d"}})`.
Pass a trusted executable path when the search path is untrusted. The backend
uses a Job Object for child cleanup. It reports errors if process assignment
is restricted by the enclosing job.

Keep a separate reader running until EOF, including while waiting for process
exit. A pending [ClosePseudoConsole](https://learn.microsoft.com/en-us/windows/console/closepseudoconsole)
can wait for buffered output on older Windows builds. Context cancellation and
explicit Close stop the job and close the host pipes. Call Wait to observe the
process status. Windows tests check real console handles, resize, input/output,
normal exit and cancellation. Run `go test -run TestConPTY ./omniui/plugins/terminal`
on Windows for native validation. A successful cross-build only verifies linking.

The bounded screen handles split UTF-8/escape chunks, cursor movement, line/screen erasing, SGR colors, bold/italic/underline/inverse, alternate screen and resizing. Basic committed text and navigation keys are delivered through OnInput. Pass ViewOptions.ScrollState to show bounded scrollback with wheel/scrollbar navigation. Output follows the live tail until the user scrolls away; typing returns to the live screen. Custom painting visits only visible rows. The main screen and history reflow logical lines on resize; the alternate screen retains a fixed grid. ViewportCells reports cell dimensions from the outer /scroll viewport. The terminal owns its flat background and focus indication: active block/bar/underline cursor (DECSCUSR), inactive hollow cursor, with no generic form focus ring. Glyphs are positioned and clipped to their cells. Common box/block glyphs and Powerline branch U+E0A0 and separators U+E0B0–U+E0B3 are drawn geometrically; this does not supply all Nerd Font icons.

Chinese/fullwidth glyphs occupy two cells; combining accents, emoji modifiers, ZWJ continuations and regional pairs are retained across PTY chunks. This is bounded cluster handling, not a complete Unicode grapheme segmentation engine.

Remaining work includes complex-script grapheme segmentation, complete VT modes/margins/replies, search, mouse reporting and advanced key modes. Opening Studio’s Unix terminal plugin demo starts an interactive login shell in the user’s home directory via a PTY. It uses an absolute $SHELL, falling back to /bin/zsh on macOS or /bin/sh on Linux. OSC 0 and 2 update the window title. Resizing adjusts the PTY grid, and exiting the shell closes its demo window. The viewport connects scrollback, drag selection, clipboard and preedit, and closing the window cancels its session. Unsupported escape strings are ignored. VT coverage is partial.


The omnicode consumer validates the macOS native event path with an interactive
login shell: PTY size across repeated frames and native resizing, blank-viewport
focus, long-history wheel scrolling, input after an NSMenu cancellation, Ctrl+C,
and Chinese preedit/commit. Pixel tests cover light/dark, 1×/2×, active/inactive
cursor shapes and the absence of a generic form outline. This does not establish
full terminal protocol coverage or native support on other platforms.

In the [Windows 11 ARM session test](../../../docs/benchmarks/conpty-2026-12-22.txt),
arm64 and emulated amd64 executables each completed three rounds of console
read/write, resize, normal exit and cancellation. The launcher had redirected
standard handles. The backend explicitly requests fresh console handles and
continues consuming final output during cancellation. Native x64 hardware and
full-screen application behavior require additional testing.
