package audio

import (
	"context"
	"errors"
	"time"
)

type Source string

const (
	SourceSystem     Source = "system"
	SourceMicrophone Source = "microphone"
)

type StreamState string

const (
	StateStopped      StreamState = "stopped"
	StateStarting     StreamState = "starting"
	StateActive       StreamState = "active"
	StateReconnecting StreamState = "reconnecting"
	StateFailed       StreamState = "failed"
)

var (
	ErrUnsupportedPlatform = errors.New("audio capture is only supported on Windows")
	ErrEngineAlreadyStarted = errors.New("audio engine instances can only be started once")
)

type Config struct {
	SampleRate       int
	BufferDuration   time.Duration
	ReadWindow       time.Duration
	FrameQueueDepth  int
	InitialRetryDelay time.Duration
	MaxRetryDelay     time.Duration
}

func DefaultConfig() Config {
	return Config{
		SampleRate:        48000,
		BufferDuration:    50 * time.Millisecond,
		ReadWindow:        10 * time.Millisecond,
		FrameQueueDepth:   64,
		InitialRetryDelay: 500 * time.Millisecond,
		MaxRetryDelay:     5 * time.Second,
	}
}

func (c Config) normalized() Config {
	defaults := DefaultConfig()
	if c.SampleRate <= 0 {
		c.SampleRate = defaults.SampleRate
	}
	if c.BufferDuration <= 0 {
		c.BufferDuration = defaults.BufferDuration
	}
	if c.ReadWindow <= 0 {
		c.ReadWindow = defaults.ReadWindow
	}
	if c.FrameQueueDepth <= 0 {
		c.FrameQueueDepth = defaults.FrameQueueDepth
	}
	if c.InitialRetryDelay <= 0 {
		c.InitialRetryDelay = defaults.InitialRetryDelay
	}
	if c.MaxRetryDelay <= 0 {
		c.MaxRetryDelay = defaults.MaxRetryDelay
	}
	if c.MaxRetryDelay < c.InitialRetryDelay {
		c.MaxRetryDelay = c.InitialRetryDelay
	}
	return c
}

type StreamStatus struct {
	Source        Source      `json:"source"`
	State         StreamState `json:"state"`
	SampleRate    int         `json:"sampleRate"`
	Channels      int         `json:"channels"`
	Format        string      `json:"format"`
	BufferMillis  int         `json:"bufferMillis"`
	RMS           float64     `json:"rms"`
	Peak          float64     `json:"peak"`
	Frames        int64       `json:"frames"`
	DroppedFrames int64       `json:"droppedFrames"`
	LastError     string      `json:"lastError,omitempty"`
}

type Snapshot struct {
	Running    bool         `json:"running"`
	System     StreamStatus `json:"system"`
	Microphone StreamStatus `json:"microphone"`
}

func InitialSnapshot() Snapshot {
	return Snapshot{
		System: StreamStatus{Source: SourceSystem, State: StateStopped},
		Microphone: StreamStatus{Source: SourceMicrophone, State: StateStopped},
	}
}

// Frame owns its PCM buffer. Consumers may retain Data after receiving it.
// Frames are delivered separately for system audio and microphone.
type Frame struct {
	Source     Source
	SampleRate int
	Channels   int
	CapturedAt time.Time
	Data       []byte
}

type Engine interface {
	Start(context.Context) error
	Stop() error
	Snapshot() Snapshot
	SystemFrames() <-chan Frame
	MicrophoneFrames() <-chan Frame
}

func NextRetryDelay(current, initial, maximum time.Duration) time.Duration {
	if current <= 0 {
		return initial
	}
	if current >= maximum/2 {
		return maximum
	}
	next := current * 2
	if next > maximum {
		return maximum
	}
	return next
}
