package main

import (
	"testing"

	"github.com/24dso-lab/voice_helper/internal/providersettings"
)

func TestSaveProviderSettingsPreservesScreenCaptureProtection(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())

	settings := providersettings.Defaults()
	settings.ContentProtectionEnabled = true
	if err := providersettings.Save(settings); err != nil {
		t.Fatalf("save initial settings: %v", err)
	}

	service := &AppService{}
	if err := service.SaveProviderSettings(ProviderSettingsInput{
		DeepgramEndpointing: 5000,
		LLMTimeout:          "30s",
		LLMMaxTokens:        1024,
		LLMTemperature:      0.2,
	}); err != nil {
		t.Fatalf("SaveProviderSettings() error = %v", err)
	}

	got, _, err := providersettings.Load()
	if err != nil {
		t.Fatalf("load settings: %v", err)
	}
	if !got.ContentProtectionEnabled {
		t.Fatal("provider settings save reset screen capture protection")
	}
}
