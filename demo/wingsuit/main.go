package main

import (
	_ "embed"
	"log"

	"github.com/herlanai/omnigo"
	"github.com/herlanai/omnigo/demo/wingsuit/flight"
)

//go:embed assets/icon.png
var icon []byte

func main() {
	if err := omnigo.Run(omnigo.Options{Icon: icon, GoWindow: func(env omnigo.WindowEnvironment) (omnigo.ContentWindowOptions, error) {
		return flight.Window(env.WindowServices), nil
	}}); err != nil {
		log.Fatal(err)
	}
}
