package main

import (
	"testing"

	"github.com/24dso-lab/voice_helper/internal/audio"
)

func TestAppServiceGetRuntimeStatus(t *testing.T) {
	service := &AppService{}

	if got := service.GetRuntimeStatus(); got != "ready" {
		t.Fatalf("GetRuntimeStatus() = %q, want %q", got, "ready")
	}
}

func TestAppServiceGetAudioStatusBeforeCapture(t *testing.T) {
	service := &AppService{}
	status := service.GetAudioStatus()

	if status.Running {
		t.Fatal("audio engine must not run before explicit user start")
	}
	if status.System.State != string(audio.StateStopped) {
		t.Fatalf("system state = %q, want %q", status.System.State, audio.StateStopped)
	}
	if status.Microphone.State != string(audio.StateStopped) {
		t.Fatalf("microphone state = %q, want %q", status.Microphone.State, audio.StateStopped)
	}
}

func TestAudioStatusConversion(t *testing.T) {
	snapshot := audio.Snapshot{
		Running: true,
		System: audio.StreamStatus{
			Source: audio.SourceSystem, State: audio.StateActive,
			SampleRate: 48000, Channels: 2, Format: "f32",
			BufferMillis: 50, RMS: 0.25, Peak: 0.5, Frames: 48000,
		},
		Microphone: audio.StreamStatus{
			Source: audio.SourceMicrophone, State: audio.StateReconnecting,
			LastError: "device invalidated",
		},
	}

	got := audioStatusFromSnapshot(snapshot)
	if !got.Running {
		t.Fatal("Running = false, want true")
	}
	if got.System.SampleRate != 48000 || got.System.Channels != 2 || got.System.Frames != 48000 {
		t.Fatalf("unexpected system status: %+v", got.System)
	}
	if got.Microphone.State != string(audio.StateReconnecting) || got.Microphone.LastError != "device invalidated" {
		t.Fatalf("unexpected microphone status: %+v", got.Microphone)
	}
}

func TestStartAudioCaptureRequiresStartedService(t *testing.T) {
	service := &AppService{}
	if err := service.StartAudioCapture(); err == nil || err.Error() != "audio service has not started" {
		t.Fatalf("StartAudioCapture() error = %v, want service-not-started error", err)
	}
}
