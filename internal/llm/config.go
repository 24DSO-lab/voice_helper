package llm

import (
	"errors"
	"strconv"
	"strings"
	"time"
)

// LoadOpenAICompatibleConfig reads optional LLM settings from the Go process
// environment. The API key is returned only in this backend-side config.
func LoadOpenAICompatibleConfig(getenv func(string) string) (OpenAICompatibleConfig, bool, error) {
	if getenv == nil {
		return OpenAICompatibleConfig{}, false, errors.New("LLM environment reader is required")
	}

	baseURL := strings.TrimSpace(getenv("LLM_BASE_URL"))
	model := strings.TrimSpace(getenv("LLM_MODEL"))
	if baseURL == "" && model == "" {
		return OpenAICompatibleConfig{}, false, nil
	}
	if baseURL == "" || model == "" {
		return OpenAICompatibleConfig{}, false, errors.New("both LLM_BASE_URL and LLM_MODEL are required")
	}

	cfg := OpenAICompatibleConfig{
		BaseURL: baseURL,
		Model: model,
		APIKey: getenv("LLM_API_KEY"),
	}

	if value := strings.TrimSpace(getenv("LLM_TIMEOUT")); value != "" {
		timeout, err := time.ParseDuration(value)
		if err != nil {
			return OpenAICompatibleConfig{}, false, errors.New("LLM_TIMEOUT must be a valid Go duration")
		}
		cfg.Timeout = timeout
	}
	if value := strings.TrimSpace(getenv("LLM_MAX_TOKENS")); value != "" {
		maxTokens, err := strconv.Atoi(value)
		if err != nil {
			return OpenAICompatibleConfig{}, false, errors.New("LLM_MAX_TOKENS must be an integer")
		}
		cfg.MaxTokens = maxTokens
	}
	if value := strings.TrimSpace(getenv("LLM_TEMPERATURE")); value != "" {
		temperature, err := strconv.ParseFloat(value, 64)
		if err != nil {
			return OpenAICompatibleConfig{}, false, errors.New("LLM_TEMPERATURE must be a number")
		}
		cfg.Temperature = temperature
	}
	if value := strings.TrimSpace(getenv("LLM_ALLOW_INSECURE_LOCAL_HTTP")); value != "" {
		allowHTTP, err := strconv.ParseBool(value)
		if err != nil {
			return OpenAICompatibleConfig{}, false, errors.New("LLM_ALLOW_INSECURE_LOCAL_HTTP must be true or false")
		}
		cfg.AllowInsecureLocalHTTP = allowHTTP
	}

	return cfg, true, nil
}
