package providersettings

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSaveAndLoad(t *testing.T) {
	root := t.TempDir()
	t.Setenv("LOCALAPPDATA", root)

	want := Defaults()
	want.DeepgramEndpointing = 650
	want.LLMBaseURL = "https://api.example.test/v1"
	want.LLMModel = "example-model"
	want.LLMTimeout = "45s"
	want.LLMMaxTokens = 512
	want.LLMTemperature = 0.4
	want.ContentProtectionEnabled = true

	if err := Save(want); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	got, found, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if !found {
		t.Fatal("Load() found = false, want true")
	}
	if got != want {
		t.Fatalf("Load() = %#v, want %#v", got, want)
	}
	if _, err := os.Stat(filepath.Join(root, "Voice Helper", "settings.json")); err != nil {
		t.Fatalf("settings file was not created: %v", err)
	}
}

func TestContentProtectionDefaultsToDisabled(t *testing.T) {
	settings := Defaults()
	if settings.ContentProtectionEnabled {
		t.Fatal("content protection must be disabled by default")
	}
}

func TestSaveRejectsInvalidSettings(t *testing.T) {
	tests := []struct {
		name string
		edit func(*Settings)
	}{
		{name: "Flux timeout too low", edit: func(s *Settings) { s.DeepgramEndpointing = 499 }},
		{name: "Flux timeout too high", edit: func(s *Settings) { s.DeepgramEndpointing = 60001 }},
		{name: "base url without model", edit: func(s *Settings) { s.LLMBaseURL = "https://api.example.test/v1" }},
		{name: "model without base url", edit: func(s *Settings) { s.LLMModel = "model" }},
		{name: "invalid timeout", edit: func(s *Settings) { s.LLMTimeout = "tomorrow" }},
		{name: "tokens out of range", edit: func(s *Settings) { s.LLMMaxTokens = 4097 }},
		{name: "temperature out of range", edit: func(s *Settings) { s.LLMTemperature = 2.1 }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			settings := Defaults()
			test.edit(&settings)
			if err := Save(settings); err == nil {
				t.Fatal("Save() error = nil, want validation error")
			}
		})
	}
}

func TestLoadMigratesLegacyNovaEndpointing(t *testing.T) {
	root := t.TempDir()
	t.Setenv("LOCALAPPDATA", root)
	path := filepath.Join(root, "Voice Helper", "settings.json")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil { t.Fatal(err) }
	if err := os.WriteFile(path, []byte(`{"deepgramEndpointing":400}`), 0600); err != nil { t.Fatal(err) }
	got, found, err := Load()
	if err != nil { t.Fatal(err) }
	if !found { t.Fatal("Load() found = false, want true") }
	if got.DeepgramEndpointing != 5000 {
		t.Fatalf("migrated Flux timeout = %d, want 5000", got.DeepgramEndpointing)
	}
}
