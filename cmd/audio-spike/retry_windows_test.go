//go:build windows

package main

import (
	"testing"
	"time"
)

func TestNextRetryDelay(t *testing.T) {
	tests := []struct {
		name    string
		current time.Duration
		want    time.Duration
	}{
		{name: "initial", current: 0, want: initialRetryDelay},
		{name: "doubles", current: 500 * time.Millisecond, want: time.Second},
		{name: "caps before overflow", current: 3 * time.Second, want: maxRetryDelay},
		{name: "stays capped", current: maxRetryDelay, want: maxRetryDelay},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := nextRetryDelay(tt.current); got != tt.want {
				t.Fatalf("nextRetryDelay(%s) = %s, want %s", tt.current, got, tt.want)
			}
		})
	}
}
