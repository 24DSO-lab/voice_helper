package main

import (
	"errors"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/24dso-lab/voice_helper/internal/llm"
	"github.com/24dso-lab/voice_helper/internal/providersettings"
)

type ProviderSettingsView struct {
	DeepgramEndpointing int     `json:"deepgramEndpointing"`
	DeepgramAPIKeyConfigured bool `json:"deepgramAPIKeyConfigured"`
	LLMBaseURL string `json:"llmBaseUrl"`
	LLMModel string `json:"llmModel"`
	LLMTimeout string `json:"llmTimeout"`
	LLMMaxTokens int `json:"llmMaxTokens"`
	LLMTemperature float64 `json:"llmTemperature"`
	LLMAllowInsecureLocalHTTP bool `json:"llmAllowInsecureLocalHttp"`
	LLMAPIKeyConfigured bool `json:"llmApiKeyConfigured"`
}

type ProviderSettingsInput struct {
	DeepgramEndpointing int `json:"deepgramEndpointing"`
	DeepgramAPIKey string `json:"deepgramApiKey"`
	LLMBaseURL string `json:"llmBaseUrl"`
	LLMModel string `json:"llmModel"`
	LLMTimeout string `json:"llmTimeout"`
	LLMMaxTokens int `json:"llmMaxTokens"`
	LLMTemperature float64 `json:"llmTemperature"`
	LLMAllowInsecureLocalHTTP bool `json:"llmAllowInsecureLocalHttp"`
	LLMAPIKey string `json:"llmApiKey"`
}

func (s *AppService) GetProviderSettings() (ProviderSettingsView, error) {
	settings, found, err := providersettings.Load()
	if err != nil { return ProviderSettingsView{}, err }
	if !found {
		settings = providersettings.Defaults()
		if baseURL := strings.TrimSpace(os.Getenv("LLM_BASE_URL")); baseURL != "" {
			settings.LLMBaseURL = baseURL
		}
		settings.LLMModel = strings.TrimSpace(os.Getenv("LLM_MODEL"))
		if value := strings.TrimSpace(os.Getenv("LLM_TIMEOUT")); value != "" { settings.LLMTimeout = value }
		if value, parseErr := strconv.Atoi(os.Getenv("LLM_MAX_TOKENS")); parseErr == nil && value > 0 { settings.LLMMaxTokens = value }
		if value, parseErr := strconv.ParseFloat(os.Getenv("LLM_TEMPERATURE"), 64); parseErr == nil { settings.LLMTemperature = value }
		settings.LLMAllowInsecureLocalHTTP = strings.EqualFold(os.Getenv("LLM_ALLOW_INSECURE_LOCAL_HTTP"), "true")
	}
	credentials := providersettings.CredentialStatusSnapshot()
	return ProviderSettingsView{
		DeepgramEndpointing: settings.DeepgramEndpointing,
		DeepgramAPIKeyConfigured: credentials.DeepgramConfigured,
		LLMBaseURL: settings.LLMBaseURL,
		LLMModel: settings.LLMModel,
		LLMTimeout: settings.LLMTimeout,
		LLMMaxTokens: settings.LLMMaxTokens,
		LLMTemperature: settings.LLMTemperature,
		LLMAllowInsecureLocalHTTP: settings.LLMAllowInsecureLocalHTTP,
		LLMAPIKeyConfigured: credentials.LLMConfigured,
	}, nil
}

// SaveProviderSettings persists non-secret settings locally and sends API keys
// directly from the Wails call to the OS credential store. Keys are never returned.
func (s *AppService) SaveProviderSettings(input ProviderSettingsInput) error {
	settings := providersettings.Settings{
		DeepgramEndpointing: input.DeepgramEndpointing,
		LLMBaseURL: strings.TrimSpace(input.LLMBaseURL),
		LLMModel: strings.TrimSpace(input.LLMModel),
		LLMTimeout: strings.TrimSpace(input.LLMTimeout),
		LLMMaxTokens: input.LLMMaxTokens,
		LLMTemperature: input.LLMTemperature,
		LLMAllowInsecureLocalHTTP: input.LLMAllowInsecureLocalHTTP,
	}
	if settings.LLMBaseURL != "" {
		timeout, err := time.ParseDuration(settings.LLMTimeout)
		if err != nil { return errors.New("LLM timeout must be a valid duration, for example 30s") }
		if _, err := llm.NewOpenAICompatibleProvider(llm.OpenAICompatibleConfig{
			BaseURL: settings.LLMBaseURL, Model: settings.LLMModel, Timeout: timeout,
			MaxTokens: settings.LLMMaxTokens, Temperature: settings.LLMTemperature,
			AllowInsecureLocalHTTP: settings.LLMAllowInsecureLocalHTTP,
		}); err != nil { return err }
	}
	if err := providersettings.Save(settings); err != nil { return err }
	if err := providersettings.SetCredentials(input.DeepgramAPIKey, input.LLMAPIKey); err != nil { return err }
	return nil
}

func (s *AppService) ClearProviderCredential(provider string) error {
	return providersettings.ClearCredential(provider)
}
