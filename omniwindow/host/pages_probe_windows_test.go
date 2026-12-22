//go:build omnigo_webview2 && (amd64 || arm64)

package host

import "errors"

func verifyNativePage(p *desktopPage) error {
	g := p.driver.(*winPage)
	parent, _, _ := pageUser.NewProc("GetParent").Call(g.child)
	visible, _, _ := pageUser.NewProc("IsWindowVisible").Call(g.child)
	if parent != p.owner.native.HWND() || visible == 0 || g.controller == nil || g.web == nil {
		return errors.New("webview2: missing visible child controller")
	}
	return nil
}
