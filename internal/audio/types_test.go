package audio

import (
	"testing"
	"time"
)

func TestDefaultConfig(t *testing.T) {
	config := DefaultConfig()
	if config.SampleRate != 48000 {
		t.Fatalf("SampleRate = %d, want 48000", config.SampleRate)
	}
	if config.BufferDuration != 50*time.Millisecond {
		t.Fatalf("BufferDuration = %s, want 50ms", config.BufferDuration)
	}
	if config.ReadWindow != 10*time.Millisecond {
		t.Fatalf("ReadWindow = %s, want 10ms", config.ReadWindow)
	}
}

func TestNextRetryDelay(t *testing.T) {
	tests := []struct {
		name    string
		current time.Duration
		want    time.Duration
	}{
		{name: "initial", current: 0, want: 500 * time.Millisecond},
		{name: "doubles", current: 500 * time.Millisecond, want: time.Second},
		{name: "caps", current: 3 * time.Second, want: 5 * time.Second},
		{name: "stays capped", current: 5 * time.Second, want: 5 * time.Second},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := NextRetryDelay(test.current, 500*time.Millisecond, 5*time.Second)
			if got != test.want {
				t.Fatalf("NextRetryDelay() = %s, want %s", got, test.want)
			}
		})
	}
}

func TestConfigNormalizationKeepsRetryMaximumAtLeastInitial(t *testing.T) {
	config := (Config{
		InitialRetryDelay: 10 * time.Second,
		MaxRetryDelay:     time.Second,
	}).normalized()

	if config.MaxRetryDelay != config.InitialRetryDelay {
		t.Fatalf("MaxRetryDelay = %s, want at least InitialRetryDelay %s", config.MaxRetryDelay, config.InitialRetryDelay)
	}
}
