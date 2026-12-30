package main

import (
	"fmt"
	"strings"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/icon/lucide"
	liquid "github.com/herlanai/omnigo/omniui/plugins/liquidclass"
)

type overlayDemo struct {
	dialog, alert, sheet, palette, popup, popover bool
	brightness, sync, notifications               bool
	toastVisible                                  bool
	name, title                                   *ui.TextBuffer
	drawer                                        ui.DrawerState
	menu, dropdown                                ui.MenuState
	context                                       ui.ContextMenuState
	commands                                      ui.CommandState
	action                                        liquid.ActionState
	slide                                         liquid.SlideState
	notices                                       liquid.ToasterState
	date                                          liquid.DateReelState
	search                                        liquid.SearchState
	sweep                                         liquid.SweepState
	page, counter                                 int
	city, mode, choice, picked, project           string
	pending                                       func(error)
	now, deadline                                 time.Duration
}

// preview prepares a fresh state for each offline sample. In the interactive
// window the same panels start closed and respond to their triggers.
func (d *overlayDemo) preview(name string) {
	*d = overlayDemo{}
	switch name {
	case "Toast":
		d.toastVisible = true
	case "Dialog":
		d.dialog = true
	case "AlertDialog":
		d.alert, d.counter = true, 3
	case "Command":
		d.palette = true
	case "Sheet":
		d.sheet, d.sync = true, true
	case "Drawer":
		d.drawer.Open = true
	case "Popup":
		d.popup = true
	case "Popover":
		d.popover, d.brightness = true, true
	case "DropdownMenu":
		d.dropdown.Open = true
	case "Menu":
		d.menu.Open = true
		d.menu.Path = []string{"move"}
	case "ContextMenu":
		d.context.Menu.Open = true
	case "Search":
		d.search.Query = ui.NewTextBuffer("o")
	case "Toaster":
		d.notices.Add(ui.ToastOptions{Title: "Collection created", Description: "Alpine light"})
		d.notices.Add(ui.ToastOptions{Title: "Saved to library", Description: "Alpine light"})
	}
}

func (d *overlayDemo) view(name string) *ui.Element {
	id := "ov/" + name
	open := func(label string, value *bool, overlay *ui.Element) *ui.Element {
		trigger := liquid.Button(id+"/trigger", label, func() { *value = true })
		switch name {
		case "Sheet":
			trigger.ButtonIcon(lucide.Settings(), 18, 8)
		case "Dialog":
			trigger.ButtonIcon(lucide.Must("share"), 17, 8).Width(106)
		}
		return ui.Column(id+"/container", trigger, overlay).Gap(0)
	}
	switch name {
	case "Command":
		if d.city == "" {
			d.city = "Choose a city"
		}
		var items []ui.CommandItem
		for _, city := range []string{"London", "Tokyo", "Paris", "Seoul", "Milan", "Singapore"} {
			items = append(items, ui.CommandItem{ID: city, Label: city, Action: func() {
				d.city, d.palette = city, false
				d.commands = ui.CommandState{}
			}})
		}
		panel := liquid.Dialog(id, "Cities", d.palette, func() { d.palette = false },
			liquid.Command(id+"/cities", &d.commands, items)).AutoFocus(id + "/cities/query")
		return open(d.city, &d.palette, panel)
	case "Dialog":
		if d.title == nil {
			d.title = ui.NewTextBuffer("Alpine light")
			d.project = d.title.String()
		}
		close := func() {
			d.dialog = false
			d.title.Set(d.project)
		}
		save := func() {
			if v := strings.TrimSpace(d.title.String()); v != "" {
				d.project = v
				close()
			}
		}
		panel := liquid.Dialog(id, "Share settings", d.dialog, close,
			ui.Text(id+"/description", "Choose a name for the shared collection.").FontSize(15),
			liquid.Input(id+"/name", "Collection name", d.title).OnSubmit(save),
			liquid.Button(id+"/save", "Save", save).ButtonIcon(lucide.Must("save"), 16, 8).
				Variant(ui.Primary).Disabled(strings.TrimSpace(d.title.String()) == ""),
		).AutoFocus(id + "/name")
		return open("Share", &d.dialog, panel)
	case "AlertDialog":
		close := func() { d.alert = false }
		panel := liquid.AlertDialog(id, "Reset counter?", "The counter will return to zero.", d.alert, close, func() {
			d.counter = 0
			close()
		})
		return ui.Row(id+"/demo-actions",
			liquid.Button(id+"/add", fmt.Sprintf("Add one · %d", d.counter), func() { d.counter++ }),
			open("Reset", &d.alert, panel),
		).Gap(12)
	case "Sheet":
		if d.name == nil {
			d.name = ui.NewTextBuffer("Alex")
		}
		return open("Settings", &d.sheet, liquid.Sheet(id, "Settings", d.sheet, ui.Right, func() { d.sheet = false },
			liquid.Field(id+"/field", "Name", liquid.Input(id+"/name", "Name", d.name), "", ""),
			liquid.Switch(id+"/sync", "Sync files", d.sync, func(v bool) { d.sync = v }),
			liquid.Switch(id+"/notices", "Notifications", d.notifications, func(v bool) { d.notifications = v }),
		))
	case "Drawer":
		if d.mode == "" {
			d.mode = "Grid"
		}
		panel := liquid.Drawer(id, "Display mode", &d.drawer, nil,
			liquid.SegmentedControl(id+"/mode", "Mode", d.mode, []ui.Option{
				{ID: "Grid", Label: "Grid"}, {ID: "List", Label: "List"}, {ID: "Gallery", Label: "Gallery"},
			}, func(v string) { d.mode, d.drawer.Open = v, false })).AutoFocus(id + "/mode/" + d.mode)
		return open("Open drawer", &d.drawer.Open, panel)
	case "DropdownMenu", "Menu", "ContextMenu":
		if d.choice == "" {
			d.choice = "Actions"
		}
		if name == "DropdownMenu" {
			trigger := liquid.Button(id+"/anchor", d.choice, nil).ButtonIcon(lucide.ChevronDown(), 17, 8)
			return liquid.DropdownMenu(id, trigger, &d.dropdown, []ui.MenuItem{
				{ID: "copy", Label: "Copy", Action: func() { d.choice = "Copied" }},
				{ID: "delete", Label: "Delete", Action: func() { d.choice = "Deleted" }},
			})
		}
		items := []ui.MenuItem{
			{ID: "favorite", Label: "Add to favorites", Action: func() { d.choice = "Favorited" }},
			{ID: "move", Label: "Move to", Children: []ui.MenuItem{
				{ID: "library", Label: "Library", Action: func() { d.choice = "In library" }},
				{ID: "archive", Label: "Archive", Action: func() { d.choice = "Archived" }},
			}},
			{ID: "line", Separator: true},
			{ID: "reset", Label: "Reset", Action: func() { d.choice = "Actions" }},
		}
		if name == "Menu" {
			return liquid.Menu(id, d.choice, &d.menu, items)
		}
		anchor := liquid.Button(id+"/anchor", "Right-click · "+d.choice, func() { d.choice = "Actions" })
		return liquid.ContextMenu(id, anchor, &d.context, items)
	case "Popover", "Popup":
		toggle := liquid.Switch(id+"/auto", "Auto brightness", d.brightness, func(v bool) { d.brightness = v })
		if name == "Popup" {
			return liquid.Popup(id, "Display", d.popup, func(v bool) { d.popup = v }, toggle)
		}
		panel := liquid.Popover(id, id+"/trigger", d.popover, func() { d.popover = false }, toggle)
		return open("Display", &d.popover, panel)
	case "Tooltip", "HoverCard":
		var target, panel *ui.Element
		if name == "Tooltip" {
			target = liquid.Button(id+"/anchor", "", nil).Label("Options").
				ButtonIcon(lucide.Must("ellipsis"), 32, 0).Variant(ui.Ghost).Width(32).Height(32).CornerRadius(16)
			panel = liquid.Tooltip(id, target.ID(), "More options")
		} else {
			target = liquid.Button(id+"/anchor", "Alex Morgan", nil)
			panel = liquid.HoverCard(id, target.ID(),
				ui.Row(id+"/info", liquid.Avatar(id+"/avatar", "Alex Morgan", nil),
					ui.Column(id+"/text", ui.Label(id+"/person", "Alex Morgan"),
						ui.Text(id+"/role", "Product designer").Muted(true)).Gap(2)).Gap(12),
			)
		}
		return ui.Column(id+"/container", target, panel).Gap(0)
	case "Toast":
		if !d.toastVisible {
			return liquid.Button(id+"/show", "Show toast", func() { d.toastVisible = true }).Width(116)
		}
		return liquid.Toast(id, ui.ToastOptions{Title: "Saved to library"}, func() { d.toastVisible = false }).Width(202)
	case "Toaster":
		return ui.Column(id+"/container",
			liquid.Button(id+"/add", "Add notification", func() {
				d.notices.Add(ui.ToastOptions{Title: "Saved to library", Description: "Alpine light", Duration: 4 * time.Second})
			}),
			liquid.Toaster(id, &d.notices),
		).Gap(0)
	case "ActionButton":
		return d.actionView(id)
	case "SlideToConfirm":
		slide := liquid.SlideToConfirm(id, "Slide to confirm", &d.slide, liquid.ActionOptions{
			Start: func(done func(error)) { done(nil) }, SuccessLabel: "Confirmed",
		})
		return ui.Row(id+"/demo-actions", slide,
			liquid.IconButton(id+"/reset", "Reset", lucide.Must("rotate-ccw"), d.slide.Reset),
		).Gap(12).BoxLayout(ui.BoxLayout{AlignItems: ui.BoxCenter})
	case "DateReel":
		if d.date.Value.IsZero() {
			d.date.Value = time.Date(2028, 2, 29, 14, 30, 0, 0, time.UTC)
		}
		return liquid.DateReel(id, "Departure", &d.date, liquid.DateReelOptions{
			Mode: liquid.DateAndTime, MinYear: 2025, MaxYear: 2040,
		}).Width(396)
	case "InputWithOptions":
		if d.name == nil {
			d.name = ui.NewTextBuffer("Alex")
		}
		return liquid.InputWithOptions(id, "Name", d.name, liquid.InputOptions{
			Placeholder: "Your name", Validate: func(v string) string {
				if strings.TrimSpace(v) == "" {
					return "Enter your name"
				}
				return ""
			},
		}).Width(320)
	case "Search":
		layers := []liquid.SearchLayer{
			{ID: "cities", Label: "Cities", Items: []ui.Option{{ID: "oslo", Label: "Oslo"}, {ID: "paris", Label: "Paris"}}},
			{ID: "parks", Label: "Parks", Items: []ui.Option{{ID: "yosemite", Label: "Yosemite"}, {ID: "arches", Label: "Arches"}}},
		}
		search := liquid.Search(id, "Find cities and parks", &d.search, layers, func(_ string, o ui.Option) {
			d.picked = o.Label
		})
		return ui.Column(id+"/container", search, liquid.Badge(id+"/picked", d.picked).Hidden(d.picked == "")).Gap(12).Width(362)
	case "SweepPage":
		title := []string{"Blue hour", "Sunset", "Daybreak"}[d.page]
		content := liquid.Card(id+"/scene", ui.Heading(id+"/title", title, 2),
			liquid.Button(id+"/next", "Next scene", func() {
				d.page = (d.page + 1) % 3
				d.sweep.Start(nil)
			}))
		return liquid.SweepPage(id, &d.sweep, content).Width(286)
	}
	return nil
}

// The demonstration uses the surface clock and never schedules work on a
// goroutine. Reset cancels the pending completion before starting again.
func (d *overlayDemo) actionView(id string) *ui.Element {
	action := liquid.ActionButton(id, "Save changes", &d.action, liquid.ActionOptions{
		PendingLabel: "Saving…", SuccessLabel: "Saved",
		Start: func(done func(error)) {
			d.deadline = d.now + time.Second
			d.pending = done
		},
	}).ObserveFrame(func(now time.Duration, active, reduced bool) {
		d.now = now
		if d.pending != nil && active && (reduced || now >= d.deadline) {
			d.pending(nil)
			d.pending = nil
		}
	})
	reset := liquid.IconButton(id+"/reset", "Reset", lucide.Must("rotate-ccw"), func() {
		d.pending = nil
		d.action.Reset()
	})
	return ui.Row(id+"/demo-actions", action, reset).Gap(12)
}
