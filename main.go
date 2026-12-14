package main

import (
	"embed"
	"log"

	"github.com/24dso-lab/voice_helper/internal/providersettings"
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

	service.app = app

	settings, _, settingsErr := providersettings.Load()
	if settingsErr != nil {
		log.Printf("load window settings: %v", settingsErr)
	}
	window := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "Voice Helper",
		Width:            1180,
		Height:           780,
		BackgroundColour: application.NewRGB(12, 16, 24),
		URL:              "/",
		ContentProtectionEnabled: settings.ContentProtectionEnabled,
	})
	service.window = window

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
