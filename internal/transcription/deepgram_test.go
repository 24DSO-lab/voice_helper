package transcription

import (
	"errors"
	"net/url"
	"testing"
)

func TestDeepgramListenURLUsesFluxMultilingualRussian(t *testing.T) {
	got, err := deepgramListenURL(DeepgramConfig{Endpoint: "wss://example.test/v1/listen?tag=voice"})
	if err != nil { t.Fatal(err) }
	parsed, err := url.Parse(got)
	if err != nil { t.Fatal(err) }
	if parsed.Path != "/v2/listen" { t.Fatalf("path = %q, want /v2/listen", parsed.Path) }
	query := parsed.Query()
	want := map[string]string{
		"tag": "voice",
		"model": "flux-general-multi",
		"language_hint": "ru",
		"encoding": "linear16",
		"sample_rate": "16000",
		"eot_threshold": "0.7",
		"eot_timeout_ms": "5000",
	}
	for key, value := range want {
		if got := query.Get(key); got != value { t.Errorf("query %q = %q, want %q", key, got, value) }
	}
	if query.Has("eager_eot_threshold") { t.Fatal("eager mode should remain disabled until speculative response cancellation is implemented") }
}

func TestDeepgramListenURLEnablesConfiguredEagerTurnDetection(t *testing.T) {
	got, err := deepgramListenURL(DeepgramConfig{EagerEOTThreshold: 0.45, EOTThreshold: 0.8, EOTTimeoutMillis: 7000})
	if err != nil { t.Fatal(err) }
	parsed, err := url.Parse(got)
	if err != nil { t.Fatal(err) }
	query := parsed.Query()
	if query.Get("eager_eot_threshold") != "0.45" || query.Get("eot_threshold") != "0.8" || query.Get("eot_timeout_ms") != "7000" {
		t.Fatalf("unexpected turn settings: %v", query)
	}
}

func TestDeepgramListenURLRejectsInvalidSettings(t *testing.T) {
	cases := []struct{name string; config DeepgramConfig}{
		{name:"invalid EOT", config:DeepgramConfig{EOTThreshold:0.2}},
		{name:"invalid eager EOT", config:DeepgramConfig{EagerEOTThreshold:1.0}},
		{name:"invalid timeout", config:DeepgramConfig{EOTTimeoutMillis:100}},
	}
	for _, tc := range cases { t.Run(tc.name, func(t *testing.T) {
		if _, err := deepgramListenURL(tc.config); err == nil { t.Fatal("expected validation error") }
	}) }
}

func TestDeepgramListenURLRejectsInsecureEndpoint(t *testing.T) {
	for _, endpoint := range []string{"https://example.test/v1/listen", "ws://example.test/v1/listen", "/v1/listen"} {
		t.Run(endpoint, func(t *testing.T) {
			if _, err := deepgramListenURL(DeepgramConfig{Endpoint:endpoint}); err == nil {
				t.Fatal("deepgramListenURL() error = nil, want secure wss URL error")
			}
		})
	}
}

func TestParseDeepgramResult(t *testing.T) {
	tests := []struct{name, payload string; want TranscriptResult; wantOK, wantErr bool}{
		{
			name:"update",
			payload:`{"type":"TurnInfo","event":"Update","turn_index":3,"audio_window_start":1.25,"audio_window_end":2.0,"transcript":"Расскажите о себе"}`,
			want:TranscriptResult{Text:"Расскажите о себе", Start:1.25, Duration:0.75, Event:"Update", TurnIndex:3},
			wantOK:true,
		},
		{
			name:"eager end of turn",
			payload:`{"type":"TurnInfo","event":"EagerEndOfTurn","turn_index":4,"audio_window_start":2,"audio_window_end":4,"transcript":"Как работает Kubernetes?","end_of_turn_confidence":0.62}`,
			want:TranscriptResult{Text:"Как работает Kubernetes?", Start:2, Duration:2, Event:"EagerEndOfTurn", TurnIndex:4, Confidence:0.62},
			wantOK:true,
		},
		{
			name:"final end of turn",
			payload:`{"type":"TurnInfo","event":"EndOfTurn","turn_index":4,"audio_window_start":2,"audio_window_end":4,"transcript":"Как работает Kubernetes?","end_of_turn_confidence":0.91,"trigger":"model"}`,
			want:TranscriptResult{Text:"Как работает Kubernetes?", IsFinal:true, SpeechFinal:true, Start:2, Duration:2, Event:"EndOfTurn", TurnIndex:4, Confidence:0.91, Trigger:"model"},
			wantOK:true,
		},
		{
			name:"turn resumed",
			payload:`{"type":"TurnInfo","event":"TurnResumed","turn_index":4,"transcript":"Как работает Kubernetes? И еще"}`,
			want:TranscriptResult{Text:"Как работает Kubernetes? И еще", Event:"TurnResumed", TurnIndex:4},
			wantOK:true,
		},
		{name:"connected ignored", payload:`{"type":"Connected","request_id":"abc"}`},
		{name:"invalid json", payload:`{"type":`, wantErr:true},
		{name:"unknown event ignored", payload:`{"type":"Metadata"}`},
	}
	for _, tc := range tests { t.Run(tc.name, func(t *testing.T) {
		got, ok, err := parseDeepgramResult([]byte(tc.payload))
		if (err != nil) != tc.wantErr { t.Fatalf("parseDeepgramResult() error = %v, wantErr %v", err, tc.wantErr) }
		if err != nil { return }
		if ok != tc.wantOK { t.Fatalf("parseDeepgramResult() ok = %v, want %v", ok, tc.wantOK) }
		if got != tc.want { t.Fatalf("parseDeepgramResult() = %+v, want %+v", got, tc.want) }
	}) }
}

func TestOpenDeepgramRequiresAPIKeyBeforeDial(t *testing.T) {
	_, err := OpenDeepgram(nil, DeepgramConfig{})
	if !errors.Is(err, ErrMissingDeepgramAPIKey) { t.Fatalf("OpenDeepgram() error = %v, want %v", err, ErrMissingDeepgramAPIKey) }
}
