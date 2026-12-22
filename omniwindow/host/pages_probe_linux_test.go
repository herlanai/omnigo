//go:build !android && omnigo_webkitgtk && (amd64 || arm64)

package host

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/ebitengine/purego"
)

func TestCheckWebKitNamespaces(t *testing.T) {
	for _, key := range []string{"user/max_user_namespaces", "user/max_mnt_namespaces", "kernel/unprivileged_userns_clone"} {
		read := func(path string) ([]byte, error) {
			if path == "/proc/sys/"+key {
				return []byte("0\n"), nil
			}
			return []byte("1024\n"), nil
		}
		if err := checkWebKitNamespaces(read, 1000); err == nil || !strings.Contains(err.Error(), key) {
			t.Fatalf("expected a specific error for %q, got %v", key, err)
		}
		if key == "kernel/unprivileged_userns_clone" && checkWebKitNamespaces(read, 0) != nil {
			t.Fatal("unprivileged setting applied to root")
		}
	}
	missing := func(string) ([]byte, error) { return nil, os.ErrNotExist }
	if err := checkWebKitNamespaces(missing, 1000); err != nil {
		t.Fatalf("optional kernel setting: %v", err)
	}
}

func verifyNativePage(p *desktopPage) error {
	g := p.driver.(*gtkPage)
	var query func(uintptr, uintptr, *uintptr, *uintptr, *uintptr, *uint32) int32
	var release func(uintptr) int32
	h, err := purego.Dlopen("libX11.so.6", purego.RTLD_NOW)
	if err != nil {
		return err
	}
	defer purego.Dlclose(h)
	purego.RegisterLibFunc(&query, h, "XQueryTree")
	purego.RegisterLibFunc(&release, h, "XFree")
	var root, parent, children uintptr
	var count uint32
	ok := query(g.display, g.xid, &root, &parent, &children, &count)
	if children != 0 {
		release(children)
	}
	if ok == 0 || !g.mapped || parent != p.owner.native.NativeHandle() {
		return fmt.Errorf("embedded X11 parent %d expected %d", parent, p.owner.native.NativeHandle())
	}
	return nil
}
