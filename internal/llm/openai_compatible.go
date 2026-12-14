package llm

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	defaultRequestTimeout = 30 * time.Second
	maxRequestTimeout     = 2 * time.Minute
	defaultMaxResponse    = 1 << 20
	maxConfiguredResponse = 4 << 20
	maxRequestBytes       = 1 << 20
	defaultMaxTokens      = 1024
	maxConfiguredTokens   = 4096
	maxTemperature        = 2.0
)

// OpenAICompatibleConfig configures an OpenAI Chat Completions-compatible endpoint.
// APIKey is held only by this Go-side provider instance.
type OpenAICompatibleConfig struct {
	BaseURL                string
	APIKey                 string
	Model                  string
	Timeout                time.Duration
	MaxResponseBytes       int64
	MaxTokens              int
	Temperature            float64
	AllowInsecureLocalHTTP bool
}

// OpenAICompatibleProvider implements Provider using the Chat Completions wire format.
type OpenAICompatibleProvider struct {
	endpoint    string
	apiKey      string
	model       string
	client      *http.Client
	maxBytes    int64
	maxTokens   int
	temperature float64
}

// NewOpenAICompatibleProvider validates configuration and creates an HTTP provider.
func NewOpenAICompatibleProvider(cfg OpenAICompatibleConfig) (*OpenAICompatibleProvider, error) {
	baseURL := strings.TrimSpace(cfg.BaseURL)
	model := strings.TrimSpace(cfg.Model)
	if baseURL == "" {
		return nil, errors.New("LLM base URL is required")
	}
	if model == "" {
		return nil, errors.New("LLM model is required")
	}
	if math.IsNaN(cfg.Temperature) || math.IsInf(cfg.Temperature, 0) || cfg.Temperature < 0 || cfg.Temperature > maxTemperature {
		return nil, fmt.Errorf("LLM temperature must be between 0 and %.1f", maxTemperature)
	}

	parsed, err := url.Parse(baseURL)
	if err != nil || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return nil, errors.New("LLM base URL must be an absolute URL without credentials, query, or fragment")
	}
	switch parsed.Scheme {
	case "https":
	case "http":
		if !cfg.AllowInsecureLocalHTTP || !isLoopbackHost(parsed.Hostname()) {
			return nil, errors.New("unencrypted HTTP is allowed only when explicitly enabled for a loopback endpoint")
		}
	default:
		return nil, errors.New("LLM base URL must use HTTPS")
	}

	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = defaultRequestTimeout
	}
	if timeout > maxRequestTimeout {
		return nil, fmt.Errorf("LLM timeout must not exceed %s", maxRequestTimeout)
	}
	maxBytes := cfg.MaxResponseBytes
	if maxBytes <= 0 {
		maxBytes = defaultMaxResponse
	}
	if maxBytes > maxConfiguredResponse {
		return nil, fmt.Errorf("LLM response limit must not exceed %d bytes", maxConfiguredResponse)
	}
	maxTokens := cfg.MaxTokens
	if maxTokens <= 0 {
		maxTokens = defaultMaxTokens
	}
	if maxTokens > maxConfiguredTokens {
		return nil, fmt.Errorf("LLM max tokens must not exceed %d", maxConfiguredTokens)
	}

	return &OpenAICompatibleProvider{
		endpoint:    strings.TrimRight(baseURL, "/") + "/chat/completions",
		apiKey:      strings.TrimSpace(cfg.APIKey),
		model:       model,
		client:      &http.Client{Timeout: timeout},
		maxBytes:    maxBytes,
		maxTokens:   maxTokens,
		temperature: cfg.Temperature,
	}, nil
}

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

type chatCompletionsRequest struct {
	Model       string    `json:"model"`
	Messages    []Message `json:"messages"`
	Temperature float64          `json:"temperature"`
	MaxTokens   int              `json:"max_tokens"`
	Stream      bool             `json:"stream,omitempty"`
	ChatTemplateKwargs map[string]bool `json:"chat_template_kwargs,omitempty"`
}

type chatCompletionsResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage struct {
		CompletionTokens int `json:"completion_tokens"`
	} `json:"usage"`
}

// chatTemplateKwargs disables Nemotron 3.5's default reasoning mode for
// this text-only, low-latency interview workflow. NVIDIA documents that
// reasoning tokens share max_tokens with the visible answer; without this
// setting the model can exhaust the budget before emitting content.
func (p *OpenAICompatibleProvider) chatTemplateKwargs() map[string]bool {
	if strings.HasPrefix(strings.ToLower(p.model), "nvidia/nemotron-3.5-super-vl-120b-a12b") {
		return map[string]bool{"enable_thinking": false}
	}
	return nil
}

// Complete sends a bounded, non-streaming Chat Completions request.
func (p *OpenAICompatibleProvider) Complete(ctx context.Context, messages []Message) (string, error) {
	return p.completeWithMaxTokens(ctx, messages, p.maxTokens)
}

// CompleteWithMaxTokens allows structured tasks such as classification to
// reserve enough output budget without increasing the hint-generation budget.
func (p *OpenAICompatibleProvider) CompleteWithMaxTokens(ctx context.Context, messages []Message, maxTokens int) (string, error) {
	if maxTokens < 1 || maxTokens > maxConfiguredTokens {
		return "", fmt.Errorf("LLM max tokens must be between 1 and %d", maxConfiguredTokens)
	}
	return p.completeWithMaxTokens(ctx, messages, maxTokens)
}

func (p *OpenAICompatibleProvider) completeWithMaxTokens(ctx context.Context, messages []Message, maxTokens int) (string, error) {
	if len(messages) == 0 {
		return "", errors.New("LLM messages are required")
	}
	for _, message := range messages {
		switch message.Role {
		case "system", "user", "assistant":
		default:
			return "", fmt.Errorf("unsupported LLM message role %q", message.Role)
		}
		if strings.TrimSpace(message.Content) == "" {
			return "", errors.New("LLM message content is required")
		}
	}

	payload, err := json.Marshal(chatCompletionsRequest{
		Model: p.model, Messages: messages,
		Temperature: p.temperature, MaxTokens: maxTokens,
		ChatTemplateKwargs: p.chatTemplateKwargs(),
	})
	if err != nil {
		return "", errors.New("could not encode LLM request")
	}
	if len(payload) > maxRequestBytes {
		return "", errors.New("LLM request exceeded the configured size limit")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.endpoint, bytes.NewReader(payload))
	if err != nil {
		return "", errors.New("could not create LLM request")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if p.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+p.apiKey)
	}

	resp, err := p.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("LLM request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return "", fmt.Errorf("LLM provider returned HTTP status %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, p.maxBytes+1))
	if err != nil {
		return "", errors.New("could not read LLM response")
	}
	if int64(len(body)) > p.maxBytes {
		return "", errors.New("LLM response exceeded the configured size limit")
	}

	var decoded chatCompletionsResponse
	if err := json.Unmarshal(body, &decoded); err != nil {
		return "", errors.New("LLM provider returned an invalid response")
	}
	if len(decoded.Choices) == 0 {
		return "", errors.New("LLM provider returned no completion choices")
	}
	content := strings.TrimSpace(decoded.Choices[0].Message.Content)
	if content == "" {
		choice := decoded.Choices[0]
		return "", fmt.Errorf("LLM provider returned an empty completion (finish_reason=%q, completion_tokens=%d)", choice.FinishReason, decoded.Usage.CompletionTokens)
	}
	return content, nil
}


type chatCompletionsStreamChunk struct {
	Choices []struct {
		Delta struct {
			Content string `json:"content"`
		} `json:"delta"`
	} `json:"choices"`
}

// StreamComplete sends an OpenAI-compatible SSE Chat Completions request.
func (p *OpenAICompatibleProvider) StreamComplete(ctx context.Context, messages []Message, onDelta func(string)) error {
	if len(messages) == 0 {
		return errors.New("LLM messages are required")
	}
	for _, message := range messages {
		switch message.Role {
		case "system", "user", "assistant":
		default:
			return fmt.Errorf("unsupported LLM message role %q", message.Role)
		}
		if strings.TrimSpace(message.Content) == "" {
			return errors.New("LLM message content is required")
		}
	}
	payload, err := json.Marshal(chatCompletionsRequest{
		Model:p.model, Messages:messages, Temperature:p.temperature,
		MaxTokens:p.maxTokens, Stream:true,
		ChatTemplateKwargs:p.chatTemplateKwargs(),
	})
	if err != nil { return errors.New("could not encode LLM request") }
	if len(payload) > maxRequestBytes { return errors.New("LLM request exceeded the configured size limit") }

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.endpoint, bytes.NewReader(payload))
	if err != nil { return errors.New("could not create LLM request") }
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	if p.apiKey != "" { req.Header.Set("Authorization", "Bearer "+p.apiKey) }

	resp, err := p.client.Do(req)
	if err != nil { return fmt.Errorf("LLM streaming request failed: %w", err) }
	defer resp.Body.Close()
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("LLM provider returned HTTP status %d", resp.StatusCode)
	}

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 4096), int(p.maxBytes))
	var total int64
	var contentBytes int
	for scanner.Scan() {
		line := scanner.Text()
		total += int64(len(line)+1)
		if total > p.maxBytes { return errors.New("LLM stream exceeded the configured size limit") }
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "data:") { continue }
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "[DONE]" { break }
		var chunk chatCompletionsStreamChunk
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			return errors.New("LLM provider returned an invalid streaming event")
		}
		for _, choice := range chunk.Choices {
			if choice.Delta.Content == "" { continue }
			contentBytes += len(choice.Delta.Content)
			if int64(contentBytes) > p.maxBytes { return errors.New("LLM stream content exceeded the configured size limit") }
			if onDelta != nil { onDelta(choice.Delta.Content) }
		}
	}
	if err := scanner.Err(); err != nil {
		if ctx.Err() != nil { return ctx.Err() }
		return errors.New("could not read LLM streaming response")
	}
	if ctx.Err() != nil { return ctx.Err() }
	if contentBytes == 0 { return errors.New("LLM provider returned an empty streaming completion") }
	return nil
}
