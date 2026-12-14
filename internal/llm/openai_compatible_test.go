package llm

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func testProvider(t *testing.T, server *httptest.Server, mutate func(*OpenAICompatibleConfig)) *OpenAICompatibleProvider {
	t.Helper()
	cfg := OpenAICompatibleConfig{
		BaseURL: server.URL + "/v1",
		APIKey: "test-secret",
		Model: "test-model",
		Timeout: time.Second,
		MaxResponseBytes: 1024,
		MaxTokens: 128,
		Temperature: 0.2,
		AllowInsecureLocalHTTP: true,
	}
	if mutate != nil {
		mutate(&cfg)
	}
	provider, err := NewOpenAICompatibleProvider(cfg)
	if err != nil {
		t.Fatalf("NewOpenAICompatibleProvider() error = %v", err)
	}
	return provider
}

func TestCompleteSendsChatCompletionsRequest(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %q, want POST", r.Method)
		}
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("path = %q, want /v1/chat/completions", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer test-secret" {
			t.Errorf("Authorization = %q, want bearer token", got)
		}
		if got := r.Header.Get("Content-Type"); got != "application/json" {
			t.Errorf("Content-Type = %q, want application/json", got)
		}

		var payload chatCompletionsRequest
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("decode request: %v", err)
			return
		}
		if payload.Model != "test-model" || payload.MaxTokens != 128 || payload.Temperature != 0.2 {
			t.Errorf("unexpected request parameters: %+v", payload)
		}
		if len(payload.Messages) != 1 || payload.Messages[0] != (Message{Role: "user", Content: "Привет"}) {
			t.Errorf("unexpected messages: %+v", payload.Messages)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":" Краткая подсказка "}}]}`))
	}))
	defer server.Close()

	provider := testProvider(t, server, nil)
	got, err := provider.Complete(context.Background(), []Message{{Role: "user", Content: "Привет"}})
	if err != nil {
		t.Fatalf("Complete() error = %v", err)
	}
	if got != "Краткая подсказка" {
		t.Fatalf("Complete() = %q, want trimmed completion", got)
	}
}

func TestCompleteOmitsAuthorizationWhenKeyIsEmpty(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "" {
			t.Errorf("Authorization = %q, want empty", got)
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"ok"}}]}`))
	}))
	defer server.Close()

	provider := testProvider(t, server, func(cfg *OpenAICompatibleConfig) {
		cfg.APIKey = ""
	})
	if _, err := provider.Complete(context.Background(), []Message{{Role: "user", Content: "hello"}}); err != nil {
		t.Fatalf("Complete() error = %v", err)
	}
}

func TestCompleteDoesNotExposeProviderErrorBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte("private-provider-detail test-secret"))
	}))
	defer server.Close()

	provider := testProvider(t, server, nil)
	_, err := provider.Complete(context.Background(), []Message{{Role: "user", Content: "hello"}})
	if err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("Complete() error = %v, want HTTP 401", err)
	}
	if strings.Contains(err.Error(), "test-secret") || strings.Contains(err.Error(), "private-provider-detail") {
		t.Fatalf("error leaked provider response or credential: %v", err)
	}
}

func TestCompleteRejectsOversizedResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(strings.Repeat("x", 80)))
	}))
	defer server.Close()

	provider := testProvider(t, server, func(cfg *OpenAICompatibleConfig) {
		cfg.MaxResponseBytes = 32
	})
	_, err := provider.Complete(context.Background(), []Message{{Role: "user", Content: "hello"}})
	if err == nil || !strings.Contains(err.Error(), "size limit") {
		t.Fatalf("Complete() error = %v, want response size limit error", err)
	}
}

func TestCompleteRejectsMalformedAndEmptyResponses(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{name: "malformed", body: `{"choices":`},
		{name: "no choices", body: `{"choices":[]}`},
		{name: "empty content", body: `{"choices":[{"message":{"content":" "}}]}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(tt.body))
			}))
			defer server.Close()

			provider := testProvider(t, server, nil)
			if _, err := provider.Complete(context.Background(), []Message{{Role: "user", Content: "hello"}}); err == nil {
				t.Fatal("Complete() error = nil, want error")
			}
		})
	}
}

func TestCompleteHonorsContextCancellation(t *testing.T) {
	started := make(chan struct{})
	releaseHandler := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		close(started)
		select {
		case <-r.Context().Done():
		case <-releaseHandler:
		}
	}))
	defer server.Close()
	// Let the handler exit even if the server has not yet observed the
	// client's cancellation when the assertion completes.
	defer close(releaseHandler)

	provider := testProvider(t, server, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	result := make(chan error, 1)
	go func() {
		_, err := provider.Complete(ctx, []Message{{Role: "user", Content: "hello"}})
		result <- err
	}()

	<-started
	cancel()
	select {
	case err := <-result:
		if err == nil {
			t.Fatal("Complete() error = nil, want cancellation error")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Complete() did not return after context cancellation")
	}
}

func TestCompleteRejectsUnsupportedMessageRole(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("server must not be called for invalid messages")
	}))
	defer server.Close()

	provider := testProvider(t, server, nil)
	if _, err := provider.Complete(context.Background(), []Message{{Role: "tool", Content: "hello"}}); err == nil {
		t.Fatal("Complete() error = nil, want unsupported role error")
	}
}

func TestNewProviderRestrictsInsecureHTTPToExplicitLoopback(t *testing.T) {
	tests := []struct {
		name    string
		baseURL string
		allow   bool
		wantErr bool
	}{
		{name: "loopback explicitly allowed", baseURL: "http://127.0.0.1:1234/v1", allow: true},
		{name: "loopback not enabled", baseURL: "http://127.0.0.1:1234/v1", allow: false, wantErr: true},
		{name: "remote host", baseURL: "http://example.com/v1", allow: true, wantErr: true},
		{name: "https", baseURL: "https://api.example.com/v1", wantErr: false},
		{name: "credentials in URL", baseURL: "https://user:pass@example.com/v1", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewOpenAICompatibleProvider(OpenAICompatibleConfig{
				BaseURL: tt.baseURL, Model: "test-model", AllowInsecureLocalHTTP: tt.allow,
			})
			if (err != nil) != tt.wantErr {
				t.Fatalf("NewOpenAICompatibleProvider() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestNewProviderRejectsUnboundedConfiguration(t *testing.T) {
	tests := []struct {
		name string
		mutate func(*OpenAICompatibleConfig)
	}{
		{name: "timeout", mutate: func(cfg *OpenAICompatibleConfig) { cfg.Timeout = 3 * time.Minute }},
		{name: "response bytes", mutate: func(cfg *OpenAICompatibleConfig) { cfg.MaxResponseBytes = maxConfiguredResponse + 1 }},
		{name: "max tokens", mutate: func(cfg *OpenAICompatibleConfig) { cfg.MaxTokens = maxConfiguredTokens + 1 }},
		{name: "not a number temperature", mutate: func(cfg *OpenAICompatibleConfig) { cfg.Temperature = math.NaN() }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := OpenAICompatibleConfig{
				BaseURL: "https://api.example.com/v1",
				Model: "test-model",
				Timeout: time.Second,
				MaxResponseBytes: 1024,
				MaxTokens: 128,
			}
			tt.mutate(&cfg)
			if _, err := NewOpenAICompatibleProvider(cfg); err == nil {
				t.Fatal("NewOpenAICompatibleProvider() error = nil, want configuration error")
			}
		})
	}
}

func TestCompleteHonorsConfiguredTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
			return
		case <-time.After(200 * time.Millisecond):
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"late"}}]}`))
		}
	}))
	defer server.Close()

	provider := testProvider(t, server, func(cfg *OpenAICompatibleConfig) {
		cfg.Timeout = 20 * time.Millisecond
	})
	_, err := provider.Complete(context.Background(), []Message{{Role: "user", Content: "hello"}})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Complete() error = %v, want context deadline exceeded", err)
	}
}

func TestCompleteRejectsOversizedRequestBeforeNetworkCall(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("server must not be called for oversized request")
	}))
	defer server.Close()

	provider := testProvider(t, server, nil)
	_, err := provider.Complete(context.Background(), []Message{{
		Role: "user", Content: strings.Repeat("x", maxRequestBytes),
	}})
	if err == nil || !strings.Contains(err.Error(), "size limit") {
		t.Fatalf("Complete() error = %v, want request size limit error", err)
	}
}


func TestCompleteWithMaxTokensOverridesConfiguredBudget(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload chatCompletionsRequest
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("decode request: %v", err)
			return
		}
		if payload.MaxTokens != classificationMaxCompletionTokens {
			t.Errorf("max_tokens = %d, want %d", payload.MaxTokens, classificationMaxCompletionTokens)
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{}"}}]}`))
	}))
	defer server.Close()

	provider := testProvider(t, server, nil)
	if _, err := provider.CompleteWithMaxTokens(context.Background(), []Message{{Role: "user", Content: "classify"}}, classificationMaxCompletionTokens); err != nil {
		t.Fatalf("CompleteWithMaxTokens() error = %v", err)
	}
}

func TestCompleteReportsEmptyCompletionMetadata(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":""},"finish_reason":"length"}],"usage":{"completion_tokens":128}}`))
	}))
	defer server.Close()

	provider := testProvider(t, server, nil)
	_, err := provider.Complete(context.Background(), []Message{{Role: "user", Content: "classify"}})
	if err == nil || !strings.Contains(err.Error(), `finish_reason="length"`) || !strings.Contains(err.Error(), "completion_tokens=128") {
		t.Fatalf("Complete() error = %v, want completion metadata", err)
	}
}


func TestNemotronDisablesThinkingForStreamingAndNonStreamingRequests(t *testing.T) {
	for _, streaming := range []bool{false, true} {
		name := "non-streaming"
		if streaming { name = "streaming" }
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var payload map[string]any
				if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
					t.Errorf("decode request: %v", err)
					return
				}
				kwargs, ok := payload["chat_template_kwargs"].(map[string]any)
				if !ok || kwargs["enable_thinking"] != false {
					t.Errorf("chat_template_kwargs = %#v, want enable_thinking=false", payload["chat_template_kwargs"])
				}
				gotStream, _ := payload["stream"].(bool)
				if gotStream != streaming {
					t.Errorf("stream = %#v, want %v", payload["stream"], streaming)
				}
				if streaming {
					_, _ = io.WriteString(w, "data: {\\"choices\\":[{\\"delta\\":{\\"content\\":\\"ok\\"}}]}\\n\\n")
					_, _ = io.WriteString(w, "data: [DONE]\\n\\n")
					return
				}
				_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"ok"}}]}`)
			}))
			defer server.Close()

			provider := testProvider(t, server, func(cfg *OpenAICompatibleConfig) {
				cfg.Model = "nvidia/nemotron-3.5-super-vl-120b-a12b"
			})
			messages := []Message{{Role: "user", Content: "hello"}}
			if streaming {
				if err := provider.StreamComplete(context.Background(), messages, nil); err != nil {
					t.Fatalf("StreamComplete() error = %v", err)
				}
			} else if _, err := provider.Complete(context.Background(), messages); err != nil {
				t.Fatalf("Complete() error = %v", err)
			}
		})
	}
}

func TestStreamCompleteSendsSSERequestAndEmitsDeltas(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Accept") != "text/event-stream" {
			t.Errorf("Accept = %q, want text/event-stream", r.Header.Get("Accept"))
		}
		var payload chatCompletionsRequest
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("decode request: %v", err)
			return
		}
		if !payload.Stream { t.Error("stream = false, want true") }
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"Привет \"}}]}\n\n")
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"мир\"}}]}\n\n")
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer server.Close()
	provider := testProvider(t, server, nil)
	var got strings.Builder
	if err := provider.StreamComplete(context.Background(), []Message{{Role:"user",Content:"hello"}}, func(delta string) { got.WriteString(delta) }); err != nil {
		t.Fatalf("StreamComplete() error = %v", err)
	}
	if got.String() != "Привет мир" { t.Fatalf("streamed content = %q", got.String()) }
}

func TestStreamCompleteHonorsContextCancellation(t *testing.T) {
	started := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"first\"}}]}\n\n")
		w.(http.Flusher).Flush()
		close(started)
		<-r.Context().Done()
	}))
	defer server.Close()
	provider := testProvider(t, server, nil)
	ctx, cancel := context.WithCancel(context.Background())
	var result = make(chan error, 1)
	go func() { result <- provider.StreamComplete(ctx, []Message{{Role:"user",Content:"hello"}}, nil) }()
	<-started
	cancel()
	select {
	case err := <-result:
		if err == nil { t.Fatal("StreamComplete() error = nil, want cancellation") }
	case <-time.After(2*time.Second):
		t.Fatal("StreamComplete() did not return after cancellation")
	}
}
