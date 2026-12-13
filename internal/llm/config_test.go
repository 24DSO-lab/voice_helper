package llm

import (
	"strings"
	"testing"
)

func env(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func TestLoadOpenAICompatibleConfig(t *testing.T) {
	cfg, configured, err := LoadOpenAICompatibleConfig(env(map[string]string{
		"LLM_BASE_URL": " https://llm.example/v1 ",
		"LLM_MODEL": " model-a ",
		"LLM_API_KEY": "secret-value",
		"LLM_TIMEOUT": "45s",
		"LLM_MAX_TOKENS": "512",
		"LLM_TEMPERATURE": "0.4",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if !configured {
		t.Fatal("expected configuration to be present")
	}
	if cfg.BaseURL != "https://llm.example/v1" || cfg.Model != "model-a" || cfg.APIKey != "secret-value" {
		t.Fatalf("unexpected basic config: %+v", cfg)
	}
	if cfg.Timeout.String() != "45s" || cfg.MaxTokens != 512 || cfg.Temperature != 0.4 {
		t.Fatalf("unexpected optional config: %+v", cfg)
	}
}

func TestLoadOpenAICompatibleConfigUnset(t *testing.T) {
	_, configured, err := LoadOpenAICompatibleConfig(env(nil))
	if err != nil || configured {
		t.Fatalf("expected no config, configured=%v err=%v", configured, err)
	}
}

func TestLoadOpenAICompatibleConfigRequiresURLAndModel(t *testing.T) {
	_, _, err := LoadOpenAICompatibleConfig(env(map[string]string{"LLM_BASE_URL": "https://llm.example"}))
	if err == nil || !strings.Contains(err.Error(), "LLM_BASE_URL and LLM_MODEL") {
		t.Fatalf("expected missing model error, got %v", err)
	}
}

func TestLoadOpenAICompatibleConfigRejectsInvalidOptionalValues(t *testing.T) {
	tests := []struct {
		name string
		key string
		value string
	}{
		{name: "timeout", key: "LLM_TIMEOUT", value: "soon"},
		{name: "max tokens", key: "LLM_MAX_TOKENS", value: "many"},
		{name: "temperature", key: "LLM_TEMPERATURE", value: "warm"},
		{name: "local HTTP flag", key: "LLM_ALLOW_INSECURE_LOCAL_HTTP", value: "sometimes"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			values := map[string]string{
				"LLM_BASE_URL": "https://llm.example",
				"LLM_MODEL": "model-a",
				test.key: test.value,
			}
			_, _, err := LoadOpenAICompatibleConfig(env(values))
			if err == nil {
				t.Fatal("expected invalid environment value to fail")
			}
			if strings.Contains(err.Error(), "secret") {
				t.Fatalf("error unexpectedly contains a secret: %v", err)
			}
		})
	}
}
