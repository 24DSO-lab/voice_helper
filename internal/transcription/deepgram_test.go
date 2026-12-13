package transcription

import (
	"errors"
	"net/url"
	"testing"
)

func TestDeepgramListenURLUsesNova3MultilingualLinear16(t *testing.T) {
	got, err := deepgramListenURL(DeepgramConfig{Endpoint: "wss://example.test/v1/listen?tag=voice"})
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(got)
	if err != nil {
		t.Fatal(err)
	}
	query := parsed.Query()
	want := map[string]string{
		"tag":             "voice",
		"model":           "nova-3",
		"language":        "multi",
		"encoding":        "linear16",
		"sample_rate":     "16000",
		"channels":        "1",
		"interim_results": "true",
		"punctuate":       "true",
		"endpointing":     "400",
	}
	for key, value := range want {
		if got := query.Get(key); got != value {
			t.Errorf("query %q = %q, want %q", key, got, value)
		}
	}
}

func TestDeepgramListenURLRejectsInsecureEndpoint(t *testing.T) {
	for _, endpoint := range []string{
		"https://example.test/v1/listen",
		"ws://example.test/v1/listen",
		"/v1/listen",
	} {
		t.Run(endpoint, func(t *testing.T) {
			if _, err := deepgramListenURL(DeepgramConfig{Endpoint: endpoint}); err == nil {
				t.Fatal("deepgramListenURL() error = nil, want secure wss URL error")
			}
		})
	}
}

func TestParseDeepgramResult(t *testing.T) {
	tests := []struct {
		name    string
		payload string
		want    TranscriptResult
		wantOK  bool
		wantErr bool
	}{
		{
			name:    "interim",
			payload: `{"type":"Results","is_final":false,"speech_final":false,"start":1.25,"duration":0.4,"channel":{"alternatives":[{"transcript":"Расскажите о себе"}]}}`,
			want:    TranscriptResult{Text: "Расскажите о себе", Start: 1.25, Duration: 0.4},
			wantOK:  true,
		},
		{
			name:    "final utterance",
			payload: `{"type":"Results","is_final":true,"speech_final":true,"start":2,"duration":1.1,"channel":{"alternatives":[{"transcript":"Как вы решали эту задачу?"}]}}`,
			want:    TranscriptResult{Text: "Как вы решали эту задачу?", IsFinal: true, SpeechFinal: true, Start: 2, Duration: 1.1},
			wantOK:  true,
		},
		{
			name:    "metadata ignored",
			payload: `{"type":"Metadata","request_id":"abc"}`,
		},
		{
			name:    "empty alternatives ignored",
			payload: `{"type":"Results","is_final":true,"channel":{"alternatives":[]}}`,
		},
		{
			name:    "invalid json",
			payload: `{"type":`,
			wantErr: true,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, ok, err := parseDeepgramResult([]byte(test.payload))
			if (err != nil) != test.wantErr {
				t.Fatalf("parseDeepgramResult() error = %v, wantErr %v", err, test.wantErr)
			}
			if err != nil {
				return
			}
			if ok != test.wantOK {
				t.Fatalf("parseDeepgramResult() ok = %v, want %v", ok, test.wantOK)
			}
			if got != test.want {
				t.Fatalf("parseDeepgramResult() = %+v, want %+v", got, test.want)
			}
		})
	}
}

func TestOpenDeepgramRequiresAPIKeyBeforeDial(t *testing.T) {
	_, err := OpenDeepgram(nil, DeepgramConfig{})
	if !errors.Is(err, ErrMissingDeepgramAPIKey) {
		t.Fatalf("OpenDeepgram() error = %v, want %v", err, ErrMissingDeepgramAPIKey)
	}
}
