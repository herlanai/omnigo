package main

import (
	"fmt"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/icon/lucide"
	lc "github.com/herlanai/omnigo/omniui/plugins/liquidclass"
)

type controlsDemo struct {
	added, enabled, checked, favorite, pressed, radio bool
	period, destination, quality, weather, tab        string
	volume                                            float64
	score                                             int
	flags                                             map[string]bool
	bounds                                            ui.RangeSliderState
	mixed                                             ui.CheckState
	material                                          lc.Material
}

func initialControls() controlsDemo {
	return controlsDemo{enabled: true, checked: true, period: "Day", destination: "Home", quality: "Pro", weather: "Sun", tab: "Inbox", volume: 62, score: 4, flags: map[string]bool{"Bold": true}, bounds: ui.RangeSliderState{Low: 20, High: 75}, mixed: ui.Mixed}
}

func choices(names ...string) []ui.Option {
	var options []ui.Option
	for _, n := range names {
		options = append(options, ui.Option{ID: n, Label: n})
	}
	return options
}
func (d *controlsDemo) view(name string) *ui.Element {
	id := "demo/" + name
	switch name {
	case "Button":
		label, mark := "Add new", "plus"
		if d.added {
			label, mark = "Added", "check"
		}
		return lc.Button(id, label, func() { d.added = !d.added }).ButtonIcon(lucide.Must(mark), 22, 9).Width(160).Height(58).CornerRadius(29).FontSize(18)
	case "Switch":
		return lc.Switch(id, "", d.enabled, func(v bool) { d.enabled = v }).Label("Notifications").CheckSize(98, 56).SwitchThumb(47.6, true).Height(56)
	case "Slider":
		icon := "volume-2"
		if d.volume == 0 {
			icon = "volume-x"
		}
		return ui.Row(id+"/row", ui.Icon(id+"/symbol", "", lucide.Must(icon), ui.IconOptions{Size: 23}), lc.Slider(id, "Volume", d.volume, 0, 100, 1, func(v float64) { d.volume = v }).SliderThumb(39, 26).Grow(1)).Gap(13).BoxLayout(ui.BoxLayout{AlignItems: ui.BoxCenter, MaxWidth: 268})
	case "Dock":
		var items []lc.DockItem
		for i, icon := range []string{"house", "compass", "bell", "user"} {
			label := []string{"Home", "Explore", "Alerts", "Profile"}[i]
			items = append(items, lc.DockItem{ID: label, Label: label, Icon: lucide.Must(icon)})
		}
		return lc.Dock(id, "Navigation", d.destination, items, func(v string) { d.destination = v }).Width(238)
	case "SegmentedControl":
		return lc.SegmentedControl(id, "Period", d.period, choices("Day", "Week", "Month"), func(v string) { d.period = v }).Width(232)
	case "IconButton":
		b := lc.IconButton(id, "Favorite", lucide.Must("heart"), func() { d.favorite = !d.favorite }).ButtonIcon(lucide.Must("heart"), 24, 0).Width(56).Height(56).CornerRadius(28).Checked(d.favorite)
		if d.favorite {
			b.Variant(ui.Destructive)
		}
		return b
	case "Toolbar":
		var tools []ui.ToolbarItem
		for _, key := range []string{"Sun", "Cloud", "Moon"} {
			tools = append(tools, ui.ToolbarItem{ID: key, Label: key, Toggle: true, Checked: d.weather == key, Action: func() { d.weather = key }})
		}
		return lc.Toolbar(id, "Weather", tools)
	case "ButtonGroup":
		return lc.IconButtonGroup(id, "Weather", d.weather, []lc.DockItem{
			{ID: "Sun", Label: "Sun", Icon: lucide.Must("sun")}, {ID: "Cloud", Label: "Cloud", Icon: lucide.Must("cloud")}, {ID: "Moon", Label: "Moon", Icon: lucide.Must("moon")},
		}, func(v string) { d.weather = v }).Width(146)
	case "Checkbox":
		return lc.Checkbox(id, "Remember me", d.checked, func(v bool) { d.checked = v }).FontSize(15)
	case "MixedCheckbox":
		return lc.MixedCheckbox(id, "Select all", d.mixed, func(v ui.CheckState) { d.mixed = v })
	case "Radio":
		return lc.Radio(id, "Automatic", d.radio, func() { d.radio = true })
	case "RadioGroup":
		return lc.RadioGroup(id, "Quality", d.quality, choices("Free", "Pro", "Team"), func(v string) { d.quality = v })
	case "Toggle":
		return lc.Toggle(id, "Bookmark", d.pressed, func(v bool) { d.pressed = v }).ButtonIcon(lucide.Must("bookmark"), 17, 7).Width(136).FontSize(15)
	case "ToggleGroup":
		return lc.ToggleGroup(id, "Formatting", d.flags, choices("Bold", "Italic"), func(s string, v bool) { d.flags[s] = v })
	case "Rating":
		return lc.Rating(id, "Rating", d.score, 5, func(v int) { d.score = v })
	case "RangeSlider":
		return ui.Column(id+"/row", centered(id+"/readout", ui.Label(id+"/range", fmt.Sprintf("%.0f – %.0f", d.bounds.Low, d.bounds.High)).FontSize(15).Height(22)), lc.RangeSlider(id, "Price range", &d.bounds, ui.RangeSliderOptions{Min: 0, Max: 100, Step: 1})).Width(200).Gap(4)
	case "Tabs":
		return lc.Tabs(id, "Mailbox", d.tab, choices("Inbox", "Sent"), func(v string) { d.tab = v },
			centered(id+"/center", ui.Label(id+"/detail", map[string]string{"Inbox": "3 new messages", "Sent": "2 sent messages"}[d.tab]))).Width(145)
	case "Sidebar", "TabBar":
		var items []ui.NavigationItem
		for _, label := range []string{"Home", "Explore", "Alerts", "Profile"} {
			items = append(items, ui.NavigationItem{ID: label, Label: label, Action: func() { d.destination = label }})
		}
		if name == "Sidebar" {
			return lc.Sidebar(id, d.destination, items)
		}
		return lc.TabBar(id, d.destination, items)
	case "Card":
		return lc.Card(id, ui.Label(id+"/title", "San Francisco").FontSize(15).FontWeight(600),
			ui.Column(id+"/weather", ui.Icon(id+"/sun", "Clear", lucide.Must("sun"), ui.IconOptions{Size: 24}), ui.Label(id+"/conditions", "22° · Clear skies")).Gap(8)).Width(210).Height(143).Padding(20).Gap(17).BoxLayout(ui.BoxLayout{Justify: ui.BoxCenter})
	case "Glass":
		return lc.Glass(id, ui.Icon(id+"/layers", "Layers", lucide.Must("layers"), ui.IconOptions{Size: 36})).Width(124).Height(97).BoxLayout(ui.BoxLayout{AlignItems: ui.BoxCenter, Justify: ui.BoxCenter})
	case "Panel", "PanelWithMaterial", "Lens":
		title := ui.Heading(id+"/title", "Frosted glass", 2)
		description := ui.Text(id+"/body", "Switch the backdrop to compare transmission.").Muted(true).Wrap(true)
		switch name {
		case "Lens":
			return lc.Lens(id, lc.LensOptions{Bend: 6, Blur: 6, Magnification: 1.12}, title, description).Width(300).Gap(8).Padding(26)
		case "Panel":
			return lc.Panel(id, title, description).Width(300)
		case "PanelWithMaterial":
			options := []string{"Frosted", "Clear", "Opaque"}
			control := lc.SegmentedControl(id+"/m", "Material", options[d.material], choices(options...), func(v string) {
				for i, n := range options {
					if n == v {
						d.material = lc.Material(i)
					}
				}
			}).Width(302)
			return lc.PanelWithMaterial(id, d.material, title, description, control).Width(350)
		}

	}
	return nil
}
