package transcription

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/24dso-lab/voice_helper/internal/audio"
)

type fakeStreamConnection struct {
	mu sync.Mutex
	sent [][]byte
	closed chan struct{}
	closeOnce sync.Once
}

func newFakeStreamConnection() *fakeStreamConnection {
	return &fakeStreamConnection{closed: make(chan struct{})}
}

func (f *fakeStreamConnection) SendAudio(_ context.Context, pcm []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, append([]byte(nil), pcm...))
	return nil
}
func (f *fakeStreamConnection) KeepAlive(context.Context) error { return nil }
func (f *fakeStreamConnection) ReadResult(ctx context.Context) (TranscriptResult, error) {
	select {
	case <-f.closed:
		return TranscriptResult{}, errors.New("closed")
	case <-ctx.Done():
		return TranscriptResult{}, ctx.Err()
	}
}
func (f *fakeStreamConnection) CloseStream(context.Context) error {
	f.closeOnce.Do(func() { close(f.closed) })
	return nil
}
func (f *fakeStreamConnection) Close() error {
	f.closeOnce.Do(func() { close(f.closed) })
	return nil
}

func TestSystemSessionSendsOnlySystemFrames(t *testing.T) {
	frames := make(chan audio.Frame, 2)
	frames <- audio.Frame{Source: audio.SourceMicrophone, SampleRate: 48000, Channels: 1, Data: make([]byte, 480*4)}
	frames <- audio.Frame{Source: audio.SourceSystem, SampleRate: 48000, Channels: 2, Data: stereoPCM(make([]float32, 480), make([]float32, 480))}
	close(frames)

	connection := newFakeStreamConnection()
	states := make(chan string, 4)
	session := newSystemSession(frames, DeepgramConfig{APIKey: "test"}, func(context.Context, DeepgramConfig) (streamConnection, error) {
		return connection, nil
	}, func(TranscriptResult) {}, func(state, _ string) {
		states <- state
	})
	if err := session.Start(context.Background()); err != nil {
		t.Fatal(err)
	}

	select {
	case state := <-states:
		if state != "connecting" {
			t.Fatalf("first state = %q, want connecting", state)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for connecting state")
	}

	select {
	case state := <-states:
		if state != "active" {
			t.Fatalf("second state = %q, want active", state)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for active state")
	}

	select {
	case state := <-states:
		if state != "stopped" {
			t.Fatalf("terminal state = %q, want stopped", state)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for stopped state")
	}

	connection.mu.Lock()
	defer connection.mu.Unlock()
	var totalBytes int
	for _, chunk := range connection.sent {
		if len(chunk)%2 != 0 {
			t.Fatalf("sent invalid linear16 payload length %d", len(chunk))
		}
		totalBytes += len(chunk)
	}
	if totalBytes != 320 {
		t.Fatalf("sent %d linear16 bytes across %d chunks, want 320 bytes (10 ms at 16 kHz mono)", totalBytes, len(connection.sent))
	}
}

func TestSystemSessionBatchesAudioInto80MillisecondChunks(t *testing.T) {
	frames := make(chan audio.Frame, 8)
	for i := 0; i < 8; i++ {
		frames <- audio.Frame{
			Source: audio.SourceSystem, SampleRate: 48000, Channels: 2,
			Data: stereoPCM(make([]float32, 480), make([]float32, 480)),
		}
	}
	close(frames)

	connection := newFakeStreamConnection()
	states := make(chan string, 3)
	session := newSystemSession(frames, DeepgramConfig{APIKey: "test"}, func(context.Context, DeepgramConfig) (streamConnection, error) {
		return connection, nil
	}, nil, func(state, _ string) { states <- state })
	if err := session.Start(context.Background()); err != nil { t.Fatal(err) }
	select {
	case state := <-states:
		if state != "connecting" { t.Fatalf("first state = %q, want connecting", state) }
	case <-time.After(time.Second): t.Fatal("timed out waiting for connecting state")
	}
	select {
	case state := <-states:
		if state != "active" { t.Fatalf("second state = %q, want active", state) }
	case <-time.After(time.Second): t.Fatal("timed out waiting for active state")
	}
	select {
	case state := <-states:
		if state != "stopped" { t.Fatalf("terminal state = %q, want stopped", state) }
	case <-time.After(time.Second): t.Fatal("timed out waiting for stopped state")
	}

	connection.mu.Lock()
	defer connection.mu.Unlock()
	if len(connection.sent) != 1 {
		t.Fatalf("sent %d chunks, want one 80ms chunk", len(connection.sent))
	}
	if len(connection.sent[0]) != fluxAudioChunkBytes {
		t.Fatalf("chunk size = %d bytes, want %d", len(connection.sent[0]), fluxAudioChunkBytes)
	}
}

func TestSystemSessionRequiresAPIKey(t *testing.T) {
	session := newSystemSession(make(chan audio.Frame), DeepgramConfig{}, func(context.Context, DeepgramConfig) (streamConnection, error) {
		t.Fatal("connection factory must not be called without an API key")
		return nil, nil
	}, nil, nil)
	if err := session.Start(context.Background()); !errors.Is(err, ErrMissingDeepgramAPIKey) {
		t.Fatalf("Start() error = %v, want %v", err, ErrMissingDeepgramAPIKey)
	}
}
