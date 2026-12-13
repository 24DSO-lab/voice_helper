package transcription

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/24dso-lab/voice_helper/internal/audio"
)

const (
	systemAudioOutputRate = 16000
	keepAliveInterval     = 5 * time.Second
)

type streamConnection interface {
	SendAudio(context.Context, []byte) error
	KeepAlive(context.Context) error
	ReadResult(context.Context) (TranscriptResult, error)
	CloseStream(context.Context) error
	Close() error
}

type connectionFactory func(context.Context, DeepgramConfig) (streamConnection, error)

func openDeepgramConnection(ctx context.Context, config DeepgramConfig) (streamConnection, error) {
	return OpenDeepgram(ctx, config)
}

type SystemSession struct {
	frames <-chan audio.Frame
	config DeepgramConfig
	open   connectionFactory
	onText func(TranscriptResult)
	onState func(string, string)

	mu sync.Mutex
	cancel context.CancelFunc
	done chan struct{}
	started bool
	stopped bool
}

func NewSystemSession(frames <-chan audio.Frame, config DeepgramConfig, onText func(TranscriptResult), onState func(string, string)) *SystemSession {
	return newSystemSession(frames, config, openDeepgramConnection, onText, onState)
}

func newSystemSession(frames <-chan audio.Frame, config DeepgramConfig, open connectionFactory, onText func(TranscriptResult), onState func(string, string)) *SystemSession {
	return &SystemSession{frames: frames, config: config, open: open, onText: onText, onState: onState, done: make(chan struct{})}
}

func (s *SystemSession) Start(parent context.Context) error {
	if s.frames == nil {
		return errors.New("system audio frame stream is unavailable")
	}
	if strings.TrimSpace(s.config.APIKey) == "" {
		return ErrMissingDeepgramAPIKey
	}
	if parent == nil {
		parent = context.Background()
	}
	s.mu.Lock()
	if s.started || s.stopped {
		s.mu.Unlock()
		return errors.New("transcription session can only be started once")
	}
	s.started = true
	ctx, cancel := context.WithCancel(parent)
	s.cancel = cancel
	s.mu.Unlock()
	s.setState("connecting", "")
	go func() {
		defer close(s.done)
		defer cancel()
		if err := s.run(ctx); err != nil && ctx.Err() == nil {
			s.setState("failed", err.Error())
			return
		}
		s.setState("stopped", "")
	}()
	return nil
}

func (s *SystemSession) Stop() {
	s.mu.Lock()
	s.stopped = true
	if s.cancel != nil {
		s.cancel()
	}
	started := s.started
	done := s.done
	s.mu.Unlock()
	if started {
		<-done
	}
}

func (s *SystemSession) run(ctx context.Context) error {
	conn, err := s.open(ctx, s.config)
	if err != nil {
		return err
	}
	defer conn.Close()
	s.setState("active", "")

	readErrors := make(chan error, 1)
	go func() {
		for {
			result, err := conn.ReadResult(ctx)
			if err != nil {
				readErrors <- err
				return
			}
			if s.onText != nil {
				s.onText(result)
			}
		}
	}()

	ticker := time.NewTicker(keepAliveInterval)
	defer ticker.Stop()
	var converter *PCMConverter
	var inputRate, channels int

	for {
		select {
		case <-ctx.Done():
			s.closeStream(conn)
			return nil
		case err := <-readErrors:
			if ctx.Err() != nil {
				return nil
			}
			return err
		case <-ticker.C:
			if err := conn.KeepAlive(ctx); err != nil {
				return err
			}
		case frame, ok := <-s.frames:
			if !ok {
				if converter != nil {
					tail, flushErr := converter.Flush()
					if flushErr != nil {
						return flushErr
					}
					if err := conn.SendAudio(ctx, tail); err != nil {
						return err
					}
				}
				s.closeStream(conn)
				return nil
			}
			if frame.Source != audio.SourceSystem {
				continue
			}
			if frame.SampleRate <= 0 || frame.Channels <= 0 {
				continue
			}
			if converter == nil || frame.SampleRate != inputRate || frame.Channels != channels {
				if converter != nil {
					tail, flushErr := converter.Flush()
					if flushErr != nil {
						return flushErr
					}
					if err := conn.SendAudio(ctx, tail); err != nil {
						return err
					}
				}
				converter, err = NewPCMConverter(frame.SampleRate, frame.Channels, systemAudioOutputRate)
				if err != nil {
					return fmt.Errorf("configure system audio converter: %w", err)
				}
				inputRate, channels = frame.SampleRate, frame.Channels
			}
			pcm, convertErr := converter.Convert(frame.Data)
			if convertErr != nil {
				return fmt.Errorf("convert system audio frame: %w", convertErr)
			}
			if err := conn.SendAudio(ctx, pcm); err != nil {
				return err
			}
		}
	}
}

func (s *SystemSession) closeStream(conn streamConnection) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_ = conn.CloseStream(ctx)
}

func (s *SystemSession) setState(state, message string) {
	if s.onState != nil {
		s.onState(state, message)
	}
}
