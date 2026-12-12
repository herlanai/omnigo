//go:build linux && !android && (amd64 || arm64)

package clipboard

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	x "github.com/jezek/xgb/xproto"
)

func TestNativeX11Selection(t *testing.T) {
	if os.Getenv("OMNIGO_NATIVE_TEST") != "1" {
		t.Skip("requires X11")
	}
	name := fmt.Sprintf("_OMNIGO_TEST_%d", os.Getpid())
	open := func() *Clipboard {
		a, err := openSelection(name)
		if err != nil {
			t.Fatal(err)
		}
		c := &Clipboard{backend: a}
		t.Cleanup(c.Close)
		return c
	}
	owner, reader := open(), open()
	ctx := t.Context()
	for _, v := range []string{"", "Aé", "中文 😀", strings.Repeat("界🙂", 82000)} {
		d, err := New(Item{{Format: Text, Bytes: []byte(v)}, {Format: HTML, Bytes: []byte("<b>text</b>")}})
		if err != nil {
			t.Fatal(err)
		}
		released := 0
		if err = owner.Write(ctx, d, func() { released++ }); err != nil || released != 1 {
			t.Fatal(err, released)
		}
		for _, c := range []*Clipboard{reader, owner} {
			pair, err := c.Read(ctx, Text, HTML)
			if err != nil {
				t.Fatal(err)
			}
			got, err := pair.Read(ctx, 0, Text)
			if err != nil || string(got) != v {
				t.Fatal("text", len(got), len(v), err)
			}
			html, err := pair.Read(ctx, 0, HTML)
			if err != nil || string(html) != "<b>text</b>" {
				t.Fatal("html", err)
			}
		}
	}
	if err := reader.WriteText(ctx, "replacement"); err != nil {
		t.Fatal(err)
	}
	extra, _ := New(Item{{Format: Text}}, Item{{Format: HTML}})
	if err := owner.Write(ctx, extra, nil); !errors.Is(err, ErrUnsupported) {
		t.Fatal(err)
	}
	if got, err := owner.ReadText(ctx); err != nil || got != "replacement" {
		t.Fatal(got, err)
	}
	if err := reader.Clear(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := owner.ReadText(ctx); !errors.Is(err, ErrFormat) {
		t.Fatal(err)
	}
	// A non-responding selection owner must not keep a reader alive forever.
	a := owner.backend.(*xSelection)
	id, err := a.window()
	if err != nil {
		t.Fatal(err)
	}
	if err = x.SetSelectionOwnerChecked(a.conn, id, a.selection, x.TimeCurrentTime).Check(); err != nil {
		t.Fatal(err)
	}
	limited, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
	defer cancel()
	if _, err = reader.ReadText(limited); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("no timeout", err)
	}
	if err = owner.WriteText(ctx, "recovered"); err != nil {
		t.Fatal(err)
	}
	if value, err := reader.ReadText(ctx); err != nil || value != "recovered" {
		t.Fatal(value, err)
	}
}

// Run only in a disposable display. This test changes the real CLIPBOARD.
func TestXClipInterop(t *testing.T) {
	if os.Getenv("OMNIGO_ISOLATED_X11") != "1" {
		t.Skip("requires disposable Xvfb and xclip")
	}
	c, err := Open(Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	for _, size := range []int{1, 85000} {
		value := strings.Repeat("中文 😀", size)
		if err := c.WriteText(ctx, value); err != nil {
			t.Fatal(err)
		}
		got, err := exec.CommandContext(ctx, "xclip", "-selection", "clipboard", "-o").Output()
		if err != nil || string(got) != value {
			t.Fatal("outbound", err, len(got), len(value))
		}
		targets, err := exec.CommandContext(ctx, "xclip", "-selection", "clipboard", "-o", "-target", "TARGETS").Output()
		if err != nil || !bytes.Contains(targets, []byte("UTF8_STRING")) {
			t.Fatal(err, string(targets))
		}
		// xclip forks before it claims the selection. Synchronize on the
		// server's ownership change, never on process exit or a fixed delay.
		value = "external " + value
		cmd := exec.CommandContext(ctx, "xclip", "-selection", "clipboard", "-in")
		cmd.Stdin = strings.NewReader(value)
		if err := cmd.Run(); err != nil {
			t.Fatal(err)
		}
		a := c.backend.(*xSelection)
		for {
			now, err := x.GetSelectionOwner(a.conn, a.selection).Reply()
			if err != nil {
				t.Fatal(err)
			}
			if now.Owner != 0 && now.Owner != a.owner {
				break
			}
			if ctx.Err() != nil {
				t.Fatal(ctx.Err())
			}
		}
		gotText, err := c.ReadText(ctx)
		if err != nil || gotText != value {
			t.Fatal("inbound", err, len(gotText), len(value))
		}
	}
	if err := c.Clear(ctx); err != nil {
		t.Fatal(err)
	}
}
