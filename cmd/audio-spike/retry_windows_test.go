//go:build windows

package main

import (
	"errors"
	"testing"
	"time"

	"github.com/gen2brain/wasapi"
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

func TestIsRecoverableDeviceError(t *testing.T) {
	if !isRecoverableDeviceError(wasapi.ErrDeviceInvalidated) {
		t.Fatal("device invalidation must trigger recovery")
	}
	if !isRecoverableDeviceError(wasapi.ErrNotFound) {
		t.Fatal("a temporarily missing endpoint must trigger recovery")
	}
	if isRecoverableDeviceError(errors.New("access denied")) {
		t.Fatal("non-device errors must not be retried as device recovery")
	}
}
