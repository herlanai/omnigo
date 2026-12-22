//go:build darwin && (arm64 || amd64)

package host

import (
	"github.com/ebitengine/purego/objc"
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"log"
	"strings"
)

func contextMenuItems(items []ui.MenuItem, selected *func()) []NativeMenuItem {
	out := make([]NativeMenuItem, 0, len(items))
	for _, source := range items {
		item := source
		shortcut := strings.NewReplacer("⌘", "Cmd+", "⇧", "Shift+", "⌥", "Alt+", "⌃", "Ctrl+", "↩", "Enter", "⌫", "Backspace", "⎋", "Escape", "↑", "Up", "↓", "Down", "←", "Left", "→", "Right").Replace(item.Shortcut)
		value := NativeMenuItem{Label: item.Label, Accelerator: shortcut, Disabled: item.Disabled, Separator: item.Separator, Children: contextMenuItems(item.Children, selected), Action: func() {
			if !item.Disabled {
				*selected = func() {
					if item.Checked != nil {
						*item.Checked = !*item.Checked
					} else if item.Radio != nil {
						*item.Radio = item.ID
					}
					if item.Action != nil {
						item.Action()
					}
				}
			}
		}}
		if item.Checked != nil {
			value.Checked = *item.Checked
		} else if item.Radio != nil {
			value.Checked = *item.Radio == item.ID
		}
		out = append(out, value)
	}
	return out
}
func (w *window) presentContextMenu(items []ui.MenuItem, x, y float64, h *Controller) bool {
	if len(items) == 0 {
		return true
	}
	if desktopDelegate == 0 {
		if err := ConfigureDesktop(desktopCallbacks); err != nil {
			log.Print(err)
			return false
		}
	}
	var selected func()
	menu, err := buildNativeMenu(contextMenuItems(items, &selected))
	if err != nil {
		log.Print(err)
		return false
	}
	defer menu.Send(sel("release"))
	defer releaseMenuActions(menu)
	surface := w.surface
	surface.SuspendTooltips(true)
	defer surface.SuspendTooltips(false)
	if err := paint(w, h); err != nil {
		log.Print(err)
	}
	menu.Send(sel("popUpMenuPositioningItem:atLocation:inView:"), objc.ID(0), point{X: x, Y: float64(w.height) - y}, w.view)
	surface.SuspendTooltips(false)
	if selected != nil && windows[w.view] == w {
		guard(selected)
	}
	if windows[w.view] == w {
		if err := paint(w, h); err != nil {
			log.Print(err)
		}
	}
	return true
}
