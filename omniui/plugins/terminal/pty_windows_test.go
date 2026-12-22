//go:build amd64 || arm64

package terminal

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func TestConPTYProbe(t *testing.T) {
	if os.Getenv("OMNIGO_CONPTY_CHILD") != "interactive" {
		return
	}
	var mode uint32
	if err := windows.GetConsoleMode(windows.Handle(os.Stdin.Fd()), &mode); err != nil {
		t.Fatal("input is not a console", err)
	}
	if err := windows.GetConsoleMode(windows.Handle(os.Stdout.Fd()), &mode); err != nil {
		t.Fatal("output is not a console", err)
	}
	input := bufio.NewReader(os.Stdin)
	fmt.Fprintln(os.Stdout, "PTY_READY")
	line, err := input.ReadString('\n')
	if err != nil || strings.TrimSpace(line) != "ping" {
		t.Fatal("console input", line, err)
	}
	var screen windows.ConsoleScreenBufferInfo
	if err := windows.GetConsoleScreenBufferInfo(windows.Handle(os.Stdout.Fd()), &screen); err != nil {
		t.Fatal(err)
	}
	fmt.Fprintf(os.Stdout, "PTY_ACK_%dx%d\n", screen.Window.Right-screen.Window.Left+1, screen.Window.Bottom-screen.Window.Top+1)
	if _, err = input.ReadString('\n'); err != nil {
		t.Fatal(err)
	}
}

func TestConPTYSession(t *testing.T) {
	program, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"exit", "cancel"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
			defer cancel()
			p, err := Start(ctx, Options{Command: program, Args: []string{"-test.run=^TestConPTYProbe$"}, Env: []string{"OMNIGO_CONPTY_CHILD=interactive"}, Dir: t.TempDir()})
			if errors.Is(err, ErrUnsupported) {
				t.Skip(err)
			}
			if err != nil {
				t.Fatal(err)
			}
			defer p.Close()
			readUntil := func(marker string) {
				t.Helper()
				var body strings.Builder
				buf := make([]byte, 4096)
				for body.Len() < 1<<20 {
					n, err := p.Read(buf)
					body.Write(buf[:n])
					if strings.Contains(body.String(), marker) {
						return
					}
					if err != nil {
						t.Fatal(marker, body.String(), err)
					}
				}
				t.Fatal("excessive console output")
			}
			readUntil("PTY_READY")
			if err = p.Resize(0, 42); err == nil {
				t.Fatal("invalid size accepted")
			}
			if err = p.Resize(100, 30); err != nil {
				t.Fatal(err)
			}
			if _, err = p.Write([]byte("ping\r")); err != nil {
				t.Fatal(err)
			}
			readUntil("PTY_ACK_100x30")
			if mode == "cancel" {
				cancel()
				if err = p.Wait(); !errors.Is(err, context.Canceled) {
					t.Fatal(err)
				}
			} else {
				if _, err = p.Write([]byte("exit\r")); err != nil {
					t.Fatal(err)
				}
				if _, err = io.Copy(io.Discard, p); err != nil {
					t.Fatal(err)
				}
				if err = p.Wait(); err != nil {
					t.Fatal(err)
				}
			}
			if err = p.Close(); err != nil {
				t.Fatal(err)
			}
			if err = p.Resize(80, 25); !errors.Is(err, os.ErrClosed) {
				t.Fatal(err)
			}
		})
	}
}
