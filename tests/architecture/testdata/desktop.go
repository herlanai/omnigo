package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"strconv"
	"strings"

	"github.com/herlanai/omnigo"
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/plugins/terminal"
	"github.com/herlanai/omnigo/omniui/state"
)

func main() {
	var _ func(*omnigo.Tray, context.Context) ([]omnigo.MenuItem, error) = (*omnigo.Tray).MenuSnapshot
	var _ func(*omnigo.Tray, context.Context, string) error = (*omnigo.Tray).ActivateMenuItem
	tray := omnigo.TrayOptions{ID: "menu", Title: "Menu", OnMenuWillOpen: func() []omnigo.MenuItem {
		return []omnigo.MenuItem{{ID: "updates", Label: "Check"}}
	}}
	if len(tray.OnMenuWillOpen()) != 1 || omnigo.ErrTrayItemUnavailable == nil || omnigo.ErrTrayClosed == nil {
		panic("tray")
	}
	_, err := omnigo.New(omnigo.Options{
		Name:        "Desktop API",
		OnOpenFiles: func([]string) {},
		GoWindow: func(omnigo.WindowEnvironment) (omnigo.ContentWindowOptions, error) {
			return omnigo.ContentWindowOptions{Title: "Desktop API", Width: 360, Height: 260,
				View: func() *ui.Element { return ui.Text("id", "Hello") }}, nil
		},
	})
	check(err)
	doc := ui.CodeEditorState{Text: ui.NewTextBuffer("Go go 中文"), FindOptions: ui.CodeFindOptions{WholeWord: true, IgnoreCase: true}}
	n, err := doc.ReplaceAll("go", "Go!")
	check(err)
	if n != 2 || doc.Text.String() != "Go! Go! 中文" || !doc.Text.Undo() {
		panic("editor replacement")
	}
	var saved bytes.Buffer
	_, err = doc.Text.Snapshot().WriteTo(&saved)
	check(err)
	if saved.String() != doc.Text.String() {
		panic("snapshot save")
	}
	d := ui.DiffState{Old: "a\nsame\nb", New: "x\nsame\ny"}
	if d.Coarse() || !d.RevertHunks(0, 1) || !d.Undo() || !d.Redo() || d.New != d.Old {
		panic("diff")
	}
	screen, err := terminal.NewScreen(16, 2)
	check(err)
	check(screen.Feed([]byte("a\x1b[8msecret\x1b[28mb")))
	selection := &terminal.SelectionState{CopyVisibleOnly: true}
	selection.SelectAll(screen)
	if strings.TrimSpace(selection.Text()) != "ab" || strings.Contains(screen.VisibleText(), "secret") {
		panic("visible text")
	}
	options := make([]ui.Option, 100000)
	for i := range options {
		key := strconv.Itoa(i)
		options[i] = ui.Option{ID: key, Label: key}
	}
	for _, dark := range []bool{false, true} {
		surface, err := ui.NewSurface(420, 550, ui.NewTheme(dark))
		check(err)
		var rows []*ui.Element
		for _, weight := range []int{400, 500, 600, 700} {
			rows = append(rows, ui.Text(strconv.Itoa(weight), "OmniGo · Ångström").FontWeight(weight))
		}
		rows = append(rows, ui.RichText("styled", []ui.TextSpan{
			{Text: "Italic ", Italic: true}, {Text: "Bold italic", Italic: true, Bold: true},
		}, ui.RichTextOptions{}), ui.Select("options", "Numbers", &ui.SelectState{Open: true}, options))
		check(surface.Mount(ui.Column("root", rows...).Padding(16).Gap(8)))
		img, err := surface.Render()
		check(err)
		fmt.Printf("%x\n", sha256.Sum256(img.Pix))
		line := -1
		gutter := &ui.LineGutter{
			Marks:   map[int]ui.GutterMark{0: {Label: "Bookmark"}},
			OnClick: func(n int) { line = n },
		}
		check(surface.Mount(ui.CodeEditor("editor", &doc, ui.CodeEditorOptions{
			Gutter: gutter, ScrollMarks: []ui.ScrollMark{{Start: .5}},
		})))
		if !surface.Focus("editor/scroll/gutter/source/0") {
			panic("gutter focus")
		}
		check(surface.Key(ui.KeyEvent{Key: "Enter"}))
		if line != 0 {
			panic("gutter action")
		}
		d.SetText("line 1\nline 2", "change\nline 2")
		d.OldGutter, d.NewGutter = gutter, gutter
		check(surface.Mount(ui.DiffReview("review", &d, 250)))
		img, err = surface.Render()
		check(err)
		fmt.Printf("%x\n", sha256.Sum256(img.Pix))
		n := ui.NumberInputParts("quantity", "Quantity", &ui.NumberInputState{}, ui.NumberInputOptions{Max: 10, Step: 1})
		n.Input.InputMethodEnabled(false)
		price := ui.DecimalInputParts("price", "Price", &ui.DecimalInputState{Value: "2.35"}, ui.DecimalInputOptions{Step: "0.01"})
		clock := ui.TimeInputParts("clock", "Time", &ui.TimeInputState{}, ui.TimeInputOptions{TwelveHour: true})
		clock.Separator.Width(15)
		check(surface.Mount(ui.Column("form", n.Root, price.Root, clock.Root)))
		if !surface.Focus("quantity/input") || !surface.FocusWithin("form") {
			panic("input focus scope")
		}
		w, h := state.New(nil, 160.0), state.New(nil, 40.0)
		check(surface.Mount(ui.Column("row", ui.Text("label", "Size").BindWidth(w).BindHeight(h))))
		w.Set(92)
		h.Set(23)
		check(surface.FlushBindings())
		if b, ok := surface.Bounds("label"); !ok || b.W != 92 || b.H != 23 {
			panic("bound geometry")
		}
		surface.Close()
	}
}

func check(err error) {
	if err != nil {
		panic(err)
	}
}
