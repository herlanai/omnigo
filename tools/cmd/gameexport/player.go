package main

import "fmt"

// Review tooling and external file reads never enter the distributed player.
func (p project) source(release bool) []byte {
	entry, extra := preview, reload
	if release {
		entry, extra = standalone, ""
	}
	return []byte(fmt.Sprintf(entry+window, p.Game, p.Name, p.Width, p.Height, extra))
}

const standalone = `package main
import (
 _ "embed"
 "log"
 "os"
 "github.com/herlanai/omnigo"
 app %q
)
//go:embed scene.json
var scene []byte
//go:embed icon.png
var icon []byte

func main(){
 if len(os.Args)==2 && os.Args[1]=="--validate" {
  if err:=app.Validate(scene);err!=nil{log.Fatal(err)}
  return
 }
 play(scene,icon)
}
`

const preview = `package main
import (
 "errors"
 "log"
 "os"
 "github.com/herlanai/omnigo"
 "github.com/herlanai/omnigo/omniui/plugins/game/review"
 ui "github.com/herlanai/omnigo/omniui/baseui"
 app %q
)

func read(name string) []byte {
 data,err:=os.ReadFile(name)
 if err!=nil{log.Fatal(err)}
 return data
}
func main(){
 scene:=read("scene.json")
 if err:=app.Validate(append([]byte(nil),scene...));err!=nil{log.Fatal(err)}
 switch os.Args[1] {
 case "check":
 case "play": play(scene,read("icon.png"))
 case "review":
  newPlayer:=func()(func()*ui.Element,error){return app.NewPlayer(append([]byte(nil),scene...))}
  if err:=gamereview.Run(newPlayer,width,height,read("review.json"),os.Args[2]);err!=nil{log.Fatal(err)}
 default: log.Fatal("unknown mode")
 }
}
`

const window = `
const title,width,height=%q,%d,%d
func play(scene,icon []byte){
 err:=omnigo.Run(omnigo.Options{Icon:icon, GoWindow:func(env omnigo.WindowEnvironment)(omnigo.ContentWindowOptions,error){
 view,err:=app.NewPlayer(scene)
 %s
 return omnigo.ContentWindowOptions{Title:title,Width:width,Height:height,View:view},err
 }})
 if err!=nil{log.Fatal(err)}
}
`

const reload = `
 if err==nil && view!=nil && len(os.Args)>2 {
  current:=view
  view=func()*ui.Element{return current()}
  watchScene(env.Context,os.Args[2],scene,env.RunTask,func(data []byte) error {
   if err:=app.Validate(append([]byte(nil),data...));err!=nil{return err}
   next,err:=app.NewPlayer(data)
   if err!=nil{return err}
   if next==nil{return errors.New("player returned no view")}
   current=next
   return nil
  })
 }
`
