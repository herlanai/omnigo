package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"strconv"

	"github.com/herlanai/omnigo"
	ui "github.com/herlanai/omnigo/omniui/baseui"
)

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	app, err := omnigo.New(omnigo.Options{
		OnReady: func(*omnigo.Application) {
			fmt.Println("ready")
			go func() { _, _ = io.Copy(io.Discard, os.Stdin); cancel() }()
		},
		GoWindow: func(omnigo.WindowEnvironment) (omnigo.ContentWindowOptions, error) {
			n := 0
			view := func() *ui.Element {
				value := ui.Text("value", strconv.Itoa(n)).FontSize(36).FontWeight(700)
				controls := ui.Row("commands",
					ui.Button("minus", "Minus", func() { n-- }),
					ui.Button("zero", "Reset", func() { n = 0 }),
					ui.Button("plus", "Plus", func() { n++ }),
				).Gap(8).BoxLayout(ui.BoxLayout{Justify: ui.BoxCenter})
				return ui.Column("counter", value, controls).Gap(16).BoxLayout(ui.BoxLayout{AlignItems: ui.BoxCenter, Justify: ui.BoxCenter, FillWidth: true, FillHeight: true})
			}
			return omnigo.ContentWindowOptions{Title: "Counter", Width: 360, Height: 260, View: view}, nil
		},
	})
	if err != nil {
		log.Fatal(err)
	}
	if err = app.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		log.Fatal(err)
	}
}
