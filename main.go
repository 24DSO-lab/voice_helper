package main

import (
	"embed"
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// The production frontend is embedded into the desktop application.
//
//go:embed all:frontend/dist
var frontendAssets embed.FS

func main() {
	service := &AppService{}
	app := application.New(application.Options{
		Name:        "Voice Helper",
		Description: "Desktop assistant for interview preparation",
		Services: []application.Service{
			application.NewService(service),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(frontendAssets),
		},
	})

	service.SetApplication(app)

	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "Voice Helper",
		Width:            1180,
		Height:           780,
		BackgroundColour: application.NewRGB(12, 16, 24),
		URL:              "/",
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
