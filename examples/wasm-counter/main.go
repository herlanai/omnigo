package main

import (
	"context"
	"fmt"
	"log"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniwindow/browser"
)

func main() {
	count := 0
	name := ui.NewTextBuffer("")
	err := browser.Run(context.Background(), browser.Options{CanvasID: "demo", WebGL2: true, View: func() *ui.Element {
		return ui.Column("root", ui.Button("add", "Add one", func() { count++ }), ui.Text("count", fmt.Sprintf("Count: %d", count)), ui.Input("name", "Name", name)).Padding(16).Gap(12)
	}})
	if err != nil {
		log.Fatal(err)
	}
}
