// Command mobile-integration is a smoke test for an independently generated
// mobile project. Install it as app/main.go (keep the template's manifest).
package main

import (
	"log"

	"github.com/herlanai/omnigo"
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/plugins/mobilekit"
)

func main() {
	err := omnigo.RunMobile(omnigo.MobileOptions{
		Create: content,
		OnGPU: func(info omnigo.MobileGPUInfo) {
			if info.MaxTextureSize > 0 && info.Renderer != "" {
				log.Printf("OMNIGO_MOBILE_GPU %+v", info)
			}
		},
		OnReady: func() {
			log.Print("OMNIGO_MOBILE_READY")
			if state, err := mobilekit.Power(); err == nil {
				log.Printf("OMNIGO_MOBILE_POWER %+v", state)
			} else {
				log.Print(err)
			}
		},
	})
	if err != nil {
		log.Fatal(err)
	}
}

func content() omnigo.MobileContent {
	b := ui.NewTextBuffer("你好😀")
	b.OnChange = func(value string) {
		if value == "你好😀Omni123" {
			log.Print("OMNIGO_MOBILE_EDIT")
		}
	}
	page, err := mobilekit.NewPage(`<!doctype html><meta name="viewport" content="width=device-width"><body style="background:#317853;color:white"><h2>Native WebView</h2><p>OmniGo · 中文 ✓</p></body>`)
	if err != nil {
		return omnigo.MobileContent{View: func() *ui.Element { return ui.Text("error", err.Error()) }}
	}
	go func() {
		if err := <-page.Loaded(); err != nil {
			log.Print(err)
			return
		}
		log.Print("OMNIGO_MOBILE_PAGE")
	}()
	return omnigo.MobileContent{
		InitialFocus: "name", Close: page.Close,
		View: func() *ui.Element {
			return ui.Column("root",
				ui.Heading("title", "OmniGo Native", 1),
				ui.Input("name", "Name", b),
				ui.Text("mirror", "Typed: "+b.String()),
				ui.Button("copy", "Copy + feedback", func() {
					if err := mobilekit.CopyText(b.String()); err != nil {
						log.Print(err)
						return
					}
					if err := mobilekit.SelectionFeedback(); err != nil {
						log.Print(err)
					}
				}),
				ui.WebView("page", page.State()).Height(130),
			).Padding(22).Gap(10)
		},
	}
}
