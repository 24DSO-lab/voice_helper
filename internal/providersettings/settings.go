package providersettings

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/zalando/go-keyring"
)

const (
	keyringService = "Voice Helper"
	deepgramKeyID  = "deepgram-api-key"
	llmKeyID       = "llm-api-key"
)

type Settings struct {
	DeepgramEndpointing       int     `json:"deepgramEndpointing"`
	LLMBaseURL                string  `json:"llmBaseUrl"`
	LLMModel                  string  `json:"llmModel"`
	LLMTimeout                string  `json:"llmTimeout"`
	LLMMaxTokens              int     `json:"llmMaxTokens"`
	LLMTemperature            float64 `json:"llmTemperature"`
	LLMAllowInsecureLocalHTTP bool    `json:"llmAllowInsecureLocalHttp"`
	ContentProtectionEnabled   bool    `json:"contentProtectionEnabled,omitempty"`
}

type CredentialStatus struct {
	DeepgramConfigured bool `json:"deepgramConfigured"`
	LLMConfigured      bool `json:"llmConfigured"`
}

func Defaults() Settings {
	return Settings{DeepgramEndpointing: 5000, LLMTimeout: "30s", LLMMaxTokens: 1024, LLMTemperature: 0.2}
}

func settingsPath() (string, error) {
	root := strings.TrimSpace(os.Getenv("LOCALAPPDATA"))
	if root == "" {
		var err error
		root, err = os.UserConfigDir()
		if err != nil { return "", err }
	}
	return filepath.Join(root, "Voice Helper", "settings.json"), nil
}

func Load() (Settings, bool, error) {
	settings := Defaults()
	path, err := settingsPath()
	if err != nil { return settings, false, err }
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) { return settings, false, nil }
	if err != nil { return settings, false, err }
	if err := json.Unmarshal(data, &settings); err != nil {
		return Settings{}, false, errors.New("provider settings file is invalid")
	}
	// Values below 500 ms came from the legacy Nova endpointing setting.
	// Flux requires a 500 ms minimum, so migrate them to its 5 s default.
	if settings.DeepgramEndpointing < 500 {
		settings.DeepgramEndpointing = 5000
	}
	return settings, true, nil
}

func Save(settings Settings) error {
	if settings.DeepgramEndpointing < 500 || settings.DeepgramEndpointing > 60000 {
		return errors.New("Deepgram Flux end-of-turn timeout must be between 500 and 60000 ms")
	}
	if (strings.TrimSpace(settings.LLMBaseURL) == "") != (strings.TrimSpace(settings.LLMModel) == "") {
		return errors.New("LLM base URL and model must be configured together")
	}
	if settings.LLMTimeout == "" { settings.LLMTimeout = "30s" }
	timeout, err := time.ParseDuration(settings.LLMTimeout)
	if err != nil || timeout <= 0 || timeout > 2*time.Minute {
		return errors.New("LLM timeout must be positive and no longer than 2 minutes")
	}
	if settings.LLMMaxTokens < 1 || settings.LLMMaxTokens > 4096 {
		return errors.New("LLM max tokens must be between 1 and 4096")
	}
	if settings.LLMTemperature < 0 || settings.LLMTemperature > 2 {
		return errors.New("LLM temperature must be between 0 and 2")
	}
	path, err := settingsPath()
	if err != nil { return err }
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil { return err }
	data, err := json.MarshalIndent(settings, "", "  ")
	if err != nil { return err }
	temp := path + ".tmp"
	if err := os.WriteFile(temp, data, 0600); err != nil { return err }
	if err := os.Rename(temp, path); err != nil {
		_ = os.Remove(temp)
		return err
	}
	return nil
}

func CredentialStatusSnapshot() CredentialStatus {
	return CredentialStatus{
		DeepgramConfigured: hasCredential(deepgramKeyID),
		LLMConfigured: hasCredential(llmKeyID),
	}
}

func hasCredential(id string) bool {
	_, err := keyring.Get(keyringService, id)
	return err == nil
}

func SetCredentials(deepgramKey, llmKey string) error {
	if value := strings.TrimSpace(deepgramKey); value != "" {
		if err := keyring.Set(keyringService, deepgramKeyID, value); err != nil {
			return errors.New("could not save Deepgram credential to the OS credential store")
		}
	}
	if value := strings.TrimSpace(llmKey); value != "" {
		if err := keyring.Set(keyringService, llmKeyID, value); err != nil {
			return errors.New("could not save LLM credential to the OS credential store")
		}
	}
	return nil
}

func ClearCredential(provider string) error {
	id := ""
	switch provider {
	case "deepgram": id = deepgramKeyID
	case "llm": id = llmKeyID
	default: return errors.New("unknown provider")
	}
	if err := keyring.Delete(keyringService, id); err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return errors.New("could not remove credential from the OS credential store")
	}
	return nil
}

// ApplyToEnvironment keeps provider construction centralized and preserves the
// existing environment-based configuration as a backwards-compatible fallback.
func ApplyToEnvironment() error {
	settings, found, err := Load()
	if err != nil { return err }
	if found {
		_ = os.Setenv("LLM_BASE_URL", settings.LLMBaseURL)
		_ = os.Setenv("LLM_MODEL", settings.LLMModel)
		_ = os.Setenv("LLM_TIMEOUT", settings.LLMTimeout)
		_ = os.Setenv("LLM_MAX_TOKENS", strconv.Itoa(settings.LLMMaxTokens))
		_ = os.Setenv("LLM_TEMPERATURE", strconv.FormatFloat(settings.LLMTemperature, 'f', -1, 64))
		_ = os.Setenv("LLM_ALLOW_INSECURE_LOCAL_HTTP", strconv.FormatBool(settings.LLMAllowInsecureLocalHTTP))
		_ = os.Setenv("DEEPGRAM_ENDPOINTING", strconv.Itoa(settings.DeepgramEndpointing))
	}
	return nil
}

func LLMAPIKey() string {
	if value, err := keyring.Get(keyringService, llmKeyID); err == nil {
		return value
	}
	return os.Getenv("LLM_API_KEY")
}

func DeepgramAPIKey() string {
	if value, err := keyring.Get(keyringService, deepgramKeyID); err == nil {
		return value
	}
	return os.Getenv("DEEPGRAM_API_KEY")
}
