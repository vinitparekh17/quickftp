package main

import (
	"embed"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	app := &App{}
	err := wails.Run(&options.App{
		Title:     "QuickFTP",
		Width:     1100,
		Height:    750,
		MinWidth:  900,
		MinHeight: 600,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		// The same as --chrome in global.css, so that nothing flashes white at the start.
		BackgroundColour: options.NewRGB(0xf2, 0xee, 0xf4),
		Menu:             app.menu(),
		OnStartup:        app.startup,
		OnShutdown:       app.shutdown,
		OnBeforeClose:    app.beforeClose,
		// The frontend reads err.message; Wails would otherwise reject with a bare string.
		ErrorFormatter: func(err error) any { return map[string]string{"message": err.Error()} },
		// Two instances would treat each other's running deployment as interrupted.
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId:               "quickftp-5b0c6f0e-3d0b-4c0e-9a55-2f1f3c1f7a61",
			OnSecondInstanceLaunch: func(options.SecondInstanceData) { app.showWindow() },
		},
		Bind: []interface{}{
			app,
		},
	})
	if err != nil {
		println("Error:", err.Error())
	}
}
