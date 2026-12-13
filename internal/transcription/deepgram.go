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
	deepgramDefaultEndpoint = "wss://api.deepgram.com/v1/listen"
	deepgramModel           = "nova-3"
	deepgramLanguage        = "multi"
	deepgramSampleRate      = 16000
)

var ErrMissingDeepgramAPIKey = errors.New("Deepgram API key is not configured")

// DeepgramConfig contains Go-side provider settings. APIKey must never be
// copied into frontend bindings, logs, or packaged application assets.
type DeepgramConfig struct {
	APIKey      string
	Endpoint    string
	Endpointing int
}

// TranscriptResult represents one provider result. IsFinal marks a finalized
// segment; SpeechFinal marks the end of the current utterance.
type TranscriptResult struct {
	Text        string
	IsFinal     bool
	SpeechFinal bool
	Start       float64
	Duration    float64
}

// DeepgramConnection is a low-level streaming transport. It deliberately does
// not own audio capture, PCM conversion, or transcript persistence.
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

	conn, _, err := websocket.Dial(ctx, endpoint, &websocket.DialOptions{
		HTTPHeader: header,
	})
	if err != nil {
		return nil, fmt.Errorf("connect to Deepgram: %w", err)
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

	query := parsed.Query()
	query.Set("model", deepgramModel)
	query.Set("language", deepgramLanguage)
	query.Set("encoding", "linear16")
	query.Set("sample_rate", strconv.Itoa(deepgramSampleRate))
	query.Set("channels", "1")
	query.Set("interim_results", "true")
	query.Set("punctuate", "true")
	endpointing := config.Endpointing
	if endpointing <= 0 {
		endpointing = 400
	}
	query.Set("endpointing", strconv.Itoa(endpointing))
	parsed.RawQuery = query.Encode()
	return parsed.String(), nil
}

// SendAudio writes one mono linear16 little-endian audio chunk.
func (c *DeepgramConnection) SendAudio(ctx context.Context, pcm []byte) error {
	if len(pcm) == 0 {
		return nil
	}
	if len(pcm)%2 != 0 {
		return errors.New("linear16 audio chunk has an incomplete sample")
	}
	if err := c.conn.Write(ctx, websocket.MessageBinary, pcm); err != nil {
		return fmt.Errorf("send audio to Deepgram: %w", err)
	}
	return nil
}

// KeepAlive prevents an idle streaming connection from timing out.
func (c *DeepgramConnection) KeepAlive(ctx context.Context) error {
	message := []byte(`{"type":"KeepAlive"}`)
	if err := c.conn.Write(ctx, websocket.MessageText, message); err != nil {
		return fmt.Errorf("send Deepgram keepalive: %w", err)
	}
	return nil
}

// ReadResult reads until a transcript result is received. Provider control
// messages such as Metadata and UtteranceEnd are ignored by this first slice.
func (c *DeepgramConnection) ReadResult(ctx context.Context) (TranscriptResult, error) {
	for {
		messageType, payload, err := c.conn.Read(ctx)
		if err != nil {
			return TranscriptResult{}, fmt.Errorf("read Deepgram result: %w", err)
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

// CloseStream asks Deepgram to finalize and close the streaming request.
func (c *DeepgramConnection) CloseStream(ctx context.Context) error {
	message := []byte(`{"type":"CloseStream"}`)
	if err := c.conn.Write(ctx, websocket.MessageText, message); err != nil {
		return fmt.Errorf("close Deepgram stream: %w", err)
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
		Type        string  `json:"type"`
		IsFinal     bool    `json:"is_final"`
		SpeechFinal bool    `json:"speech_final"`
		Start       float64 `json:"start"`
		Duration    float64 `json:"duration"`
		Channel     struct {
			Alternatives []struct {
				Transcript string `json:"transcript"`
			} `json:"alternatives"`
		} `json:"channel"`
	}
	if err := json.Unmarshal(payload, &message); err != nil {
		return TranscriptResult{}, false, fmt.Errorf("decode Deepgram message: %w", err)
	}
	if message.Type != "Results" || len(message.Channel.Alternatives) == 0 {
		return TranscriptResult{}, false, nil
	}
	return TranscriptResult{
		Text:        message.Channel.Alternatives[0].Transcript,
		IsFinal:     message.IsFinal,
		SpeechFinal: message.SpeechFinal,
		Start:       message.Start,
		Duration:    message.Duration,
	}, true, nil
}
