package main

import (
	"cdapp-go/internal/app"
	"cdapp-go/internal/rtc"
	_ "embed"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"golang.org/x/sys/windows"
	"log"
	"os"
)

//go:embed mycd.png
var icon []byte

func main() {
	if err := rtc.Prepare(); err != nil {
		text, convErr := windows.UTF16PtrFromString(err.Error())
		if convErr != nil {
			log.Fatal(convErr)
		}
		if _, boxErr := windows.MessageBox(0, text, nil, windows.MB_ICONERROR); boxErr != nil {
			log.Fatal(boxErr)
		}
		os.Exit(1)
	}
	mygo.App.WhenReady(func() {
		var window *mygo.Window
		window = mygo.NewWindow(mygo.WindowOptions{TitleBarStyle: mygo.TitleBarHidden, HideWindowButtons: true, Title: "mycd", Width: 1240, Height: 810, MinWidth: 900, MinHeight: 560, Content: ui.View(func() { app.Desktop(func() *mygo.Window { return window }, icon) })})
		if err := window.SetIcon(icon); err != nil {
			log.Printf("窗口图标加载失败: %v", err)
		}
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
