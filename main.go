package main

import (
	"embed"
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"

	"scrcpy-panel/internal/panel"
	"scrcpy-panel/internal/store"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	path, err := store.DefaultPath()
	if err != nil {
		log.Fatal(err)
	}
	st, err := store.Open(path)
	if err != nil {
		log.Fatal(err)
	}

	var window *application.WebviewWindow
	app := application.New(application.Options{
		Name:        "scrcpy-panel",
		Description: "Desktop panel for scrcpy",
		Services:    []application.Service{application.NewService(panel.New(st))},
		Assets:      application.AssetOptions{Handler: application.AssetFileServerFS(assets)},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: "io.github.scrcpy-panel",
			OnSecondInstanceLaunch: func(application.SecondInstanceData) {
				if window != nil {
					window.Restore()
					window.Focus()
				}
			},
		},
		Mac: application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
	})

	background := application.NewRGB(255, 255, 255)
	if st.Data().Settings.Theme == "dark" {
		background = application.NewRGB(31, 31, 31)
	}
	window = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "scrcpy-panel",
		Width:            1120,
		Height:           760,
		MinWidth:         800,
		MinHeight:        520,
		BackgroundColour: background,
		URL:              "/",
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
