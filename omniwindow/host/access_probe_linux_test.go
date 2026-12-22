//go:build !android && (amd64 || arm64)

package host

import (
	"context"
	"fmt"
	"testing"

	"github.com/godbus/dbus/v5"
)

func TestATSPISignatures(t *testing.T) {
	if got := dbus.SignatureOf([]spiCacheItem{}).String(); got != "a((so)(so)(so)iiassusau)" {
		t.Fatal(got)
	}
	if got := dbus.SignatureOf([]spiActionItem{}).String(); got != "a(sss)" {
		t.Fatal(got)
	}
}

func TestATSPIUnicodeRanges(t *testing.T) {
	const text = "甲🌛乙"
	value, selection, ok := spiTextRange(text, 1, 2)
	if !ok || value != "🌛" || selection.Location != 1 || selection.Length != 2 {
		t.Fatalf("unexpected UTF-16 selection %q %+v", value, selection)
	}
	if value, _, ok := spiTextRange(text, 2, -1); !ok || value != "乙" {
		t.Fatalf("end-of-text read %q", value)
	}
	for _, r := range [][2]int32{{-1, 1}, {4, -1}, {1, 4}, {2, 1}} {
		if _, _, ok := spiTextRange(text, r[0], r[1]); ok {
			t.Fatalf("accepted invalid range %v", r)
		}
	}
	pos, removed, added := spiTextChanges(text, "甲🌜乙")
	if pos != 1 || removed != "🌛" || added != "🌜" {
		t.Fatalf("changed runes at %d: %q -> %q", pos, removed, added)
	}
	pos, removed, added = spiTextChanges(text, "甲🌛追加乙")
	if pos != 2 || removed != "" || added != "追加" {
		t.Fatalf("inserted runes at %d: %q -> %q", pos, removed, added)
	}
}

// Run a separate D-Bus client. Discover the application through the real AT-SPI
// registry and address every control through the published object paths.
func probeAccessibility(ctx context.Context, _ uintptr) error {
	bus, err := spiBus(ctx)
	if err != nil {
		return err
	}
	defer bus.Close()
	signals := make(chan *dbus.Signal, 64)
	bus.Signal(signals)
	defer bus.RemoveSignal(signals)
	if err := bus.AddMatchSignal(dbus.WithMatchMember("ChildrenChanged")); err != nil {
		return err
	}
	call := func(n spiRef, op string, args ...any) *dbus.Call {
		return bus.Object(n.Bus, n.Path).CallWithContext(ctx, op, 0, args...)
	}
	prop := func(n spiRef, field string) string {
		var value dbus.Variant
		_ = call(n, spiProperties+".Get", spiAccessible, field).Store(&value)
		v, _ := value.Value().(string)
		return v
	}
	var app spiRef
	for app.Bus == "" {
		var children []spiRef
		if err = call(spiRef{spiRegistry, spiRoot}, spiAccessible+".GetChildren").Store(&children); err != nil {
			return fmt.Errorf("AT-SPI registry: %w", err)
		}
		for _, v := range children {
			if prop(v, "Name") == accessProbeTitle {
				app = v
				break
			}
		}
		if app.Bus != "" {
			break
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("AT-SPI registry did not announce application: %w", ctx.Err())
		case <-signals:
		}
	}
	var items []spiCacheItem
	if err = call(spiRef{app.Bus, spiCachePath}, spiPrefix+"Cache.GetItems").Store(&items); err != nil {
		return err
	}
	found := map[string]spiRef{}
	for _, v := range items {
		found[prop(v.Ref, "AccessibleId")] = v.Ref
	}
	var ok bool
	for _, id := range []string{"press", "edit", "disabled"} {
		ref := found[id]
		if ref.Bus == "" {
			return fmt.Errorf("AT-SPI missing %q in %v", id, found)
		}
		var r spiRect
		if err = call(ref, spiComponent+".GetExtents", uint32(0)).Store(&r); err != nil || r.W <= 0 || r.H <= 0 {
			return fmt.Errorf("bounds %s: %+v %v", id, r, err)
		}
		if id == "edit" {
			if err = call(ref, spiComponent+".GrabFocus").Store(&ok); err != nil || !ok {
				return fmt.Errorf("AT-SPI focus: %t %v", ok, err)
			}
			if err = call(ref, spiEditable+".SetTextContents", "After 你好").Store(&ok); err != nil || !ok {
				return fmt.Errorf("AT-SPI text: %t %v", ok, err)
			}
			var got string
			if err = call(ref, spiText+".GetText", int32(0), int32(-1)).Store(&got); err != nil || got != "After 你好" {
				return fmt.Errorf("AT-SPI readback: %s %v", got, err)
			}
			if err = call(ref, spiText+".SetSelection", int32(0), int32(6), int32(8)).Store(&ok); err != nil || !ok {
				return fmt.Errorf("AT-SPI selection: %t %v", ok, err)
			}
			var start, end int32
			if err = call(ref, spiText+".GetSelection", int32(0)).Store(&start, &end); err != nil || start != 6 || end != 8 {
				return fmt.Errorf("AT-SPI selection readback: %d %d %v", start, end, err)
			}
		} else {
			if err = call(ref, spiAction+".DoAction", int32(0)).Store(&ok); err != nil || ok != (id == "press") {
				return fmt.Errorf("AT-SPI press %s: %t %v", id, ok, err)
			}
		}
	}
	return nil
}
