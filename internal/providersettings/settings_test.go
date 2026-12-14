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

func TestSaveRejectsInvalidSettings(t *testing.T) {
	tests := []struct {
		name string
		edit func(*Settings)
	}{
		{name: "endpointing too low", edit: func(s *Settings) { s.DeepgramEndpointing = 99 }},
		{name: "endpointing too high", edit: func(s *Settings) { s.DeepgramEndpointing = 5001 }},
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
