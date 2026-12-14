package transcription

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/coder/websocket"
)

const (
	deepgramDefaultEndpoint = "wss://api.deepgram.com/v2/listen"
	deepgramModel           = "flux-general-multi"
	deepgramLanguageHint    = "ru"
	deepgramSampleRate      = 16000
)

var ErrMissingDeepgramAPIKey = errors.New("Deepgram API key is not configured")

// DeepgramConfig contains Go-side provider settings. APIKey must never be
// copied into frontend bindings, logs, or packaged application assets.
type DeepgramConfig struct {
	APIKey            string
	Endpoint          string
	Endpointing       int
	EOTThreshold      float64
	EagerEOTThreshold float64
	EOTTimeoutMillis  int
	LanguageHint      string
}

// TranscriptResult represents a Flux turn event. Text is the transcript
// associated with the event; only EndOfTurn is considered final.
type TranscriptResult struct {
	Text        string
	IsFinal     bool
	SpeechFinal bool
	Start       float64
	Duration    float64
	Event       string
	TurnIndex   int
	Confidence  float64
	Trigger     string
}

// DeepgramConnection is a low-level Flux v2 WebSocket transport.
type DeepgramConnection struct {
	conn *websocket.Conn
}

func OpenDeepgram(ctx context.Context, config DeepgramConfig) (*DeepgramConnection, error) {
	if strings.TrimSpace(config.APIKey) == "" {
		return nil, ErrMissingDeepgramAPIKey
	}
	if ctx == nil {
		ctx = context.Background()
	}
	endpoint, err := deepgramListenURL(config)
	if err != nil {
		return nil, err
	}
	header := make(http.Header)
	header.Set("Authorization", "Token "+config.APIKey)
	conn, _, err := websocket.Dial(ctx, endpoint, &websocket.DialOptions{HTTPHeader: header})
	if err != nil {
		return nil, fmt.Errorf("connect to Deepgram Flux: %w", err)
	}
	conn.SetReadLimit(1 << 20)
	return &DeepgramConnection{conn: conn}, nil
}

func deepgramListenURL(config DeepgramConfig) (string, error) {
	endpoint := strings.TrimSpace(config.Endpoint)
	if endpoint == "" {
		endpoint = deepgramDefaultEndpoint
	}
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return "", fmt.Errorf("invalid Deepgram endpoint: %w", err)
	}
	if parsed.Scheme != "wss" || parsed.Host == "" {
		return "", errors.New("Deepgram endpoint must be a secure wss URL")
	}

	// Flux uses the turn-based v2 protocol; never send Flux parameters to v1.
	parsed.Path = "/v2/listen"
	parsed.RawPath = ""
	query := parsed.Query()
	query.Set("model", deepgramModel)
	query.Set("encoding", "linear16")
	query.Set("sample_rate", strconv.Itoa(deepgramSampleRate))
	languageHint := strings.TrimSpace(config.LanguageHint)
	if languageHint == "" {
		languageHint = deepgramLanguageHint
	}
	query.Set("language_hint", languageHint)

	eotThreshold := config.EOTThreshold
	if eotThreshold == 0 {
		eotThreshold = 0.7
	}
	if eotThreshold < 0.5 || eotThreshold > 1 {
		return "", errors.New("Deepgram EOT threshold must be between 0.5 and 1.0")
	}
	query.Set("eot_threshold", strconv.FormatFloat(eotThreshold, 'f', -1, 64))
	if config.EagerEOTThreshold > 0 {
		if config.EagerEOTThreshold < 0.3 || config.EagerEOTThreshold > 0.9 {
			return "", errors.New("Deepgram eager EOT threshold must be between 0.3 and 0.9")
		}
		query.Set("eager_eot_threshold", strconv.FormatFloat(config.EagerEOTThreshold, 'f', -1, 64))
	} else {
		query.Del("eager_eot_threshold")
	}
	timeout := config.EOTTimeoutMillis
	if timeout == 0 {
		timeout = 5000
	}
	if timeout < 500 || timeout > 60000 {
		return "", errors.New("Deepgram EOT timeout must be between 500 and 60000 ms")
	}
	query.Set("eot_timeout_ms", strconv.Itoa(timeout))
	parsed.RawQuery = query.Encode()
	return parsed.String(), nil
}

// SendAudio writes raw mono linear16 little-endian audio.
func (c *DeepgramConnection) SendAudio(ctx context.Context, pcm []byte) error {
	if len(pcm) == 0 {
		return nil
	}
	if len(pcm)%2 != 0 {
		return errors.New("linear16 audio chunk has an incomplete sample")
	}
	if err := c.conn.Write(ctx, websocket.MessageBinary, pcm); err != nil {
		return fmt.Errorf("send audio to Deepgram Flux: %w", err)
	}
	return nil
}

// KeepAlive is a no-op for Flux v2. The session sends continuous PCM,
// including silence; the v2 protocol does not use the v1 KeepAlive frame.
func (c *DeepgramConnection) KeepAlive(context.Context) error { return nil }

func (c *DeepgramConnection) ReadResult(ctx context.Context) (TranscriptResult, error) {
	for {
		messageType, payload, err := c.conn.Read(ctx)
		if err != nil {
			return TranscriptResult{}, fmt.Errorf("read Deepgram Flux result: %w", err)
		}
		if messageType != websocket.MessageText {
			continue
		}
		result, ok, err := parseDeepgramResult(payload)
		if err != nil {
			return TranscriptResult{}, err
		}
		if ok {
			return result, nil
		}
	}
}

func (c *DeepgramConnection) CloseStream(ctx context.Context) error {
	message := []byte("{\"type\":\"CloseStream\"}")
	if err := c.conn.Write(ctx, websocket.MessageText, message); err != nil {
		return fmt.Errorf("close Deepgram Flux stream: %w", err)
	}
	return nil
}

func (c *DeepgramConnection) Close() error {
	if err := c.conn.Close(websocket.StatusNormalClosure, "client stopped"); err != nil {
		return fmt.Errorf("close Deepgram connection: %w", err)
	}
	return nil
}

func parseDeepgramResult(payload []byte) (TranscriptResult, bool, error) {
	var message struct {
		Type                string  `json:"type"`
		Event               string  `json:"event"`
		Transcript          string  `json:"transcript"`
		TurnIndex           int     `json:"turn_index"`
		AudioWindowStart    float64 `json:"audio_window_start"`
		AudioWindowEnd      float64 `json:"audio_window_end"`
		EndOfTurnConfidence float64 `json:"end_of_turn_confidence"`
		Trigger             string  `json:"trigger"`
		Code                string  `json:"code"`
		Description         string  `json:"description"`
	}
	if err := json.Unmarshal(payload, &message); err != nil {
		return TranscriptResult{}, false, fmt.Errorf("decode Deepgram Flux message: %w", err)
	}
	switch message.Type {
	case "TurnInfo":
		if message.Event == "" {
			return TranscriptResult{}, false, errors.New("Deepgram Flux TurnInfo is missing event")
		}
		return TranscriptResult{
			Text: message.Transcript,
			IsFinal: message.Event == "EndOfTurn",
			SpeechFinal: message.Event == "EndOfTurn",
			Start: message.AudioWindowStart,
			Duration: message.AudioWindowEnd - message.AudioWindowStart,
			Event: message.Event,
			TurnIndex: message.TurnIndex,
			Confidence: message.EndOfTurnConfidence,
			Trigger: message.Trigger,
		}, true, nil
	case "Error":
		return TranscriptResult{}, false, fmt.Errorf("Deepgram Flux error %s: %s", message.Code, message.Description)
	default:
		return TranscriptResult{}, false, nil
	}
}
