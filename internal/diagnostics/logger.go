// Package diagnostics writes structured, text-only diagnostic session logs.
package diagnostics

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const maxRecordTextRunes = 8000

type Record struct {
	Timestamp time.Time      `json:"timestamp"`
	SessionID string         `json:"session_id"`
	Sequence  uint64         `json:"sequence"`
	Event     string         `json:"event"`
	Fields    map[string]any `json:"fields,omitempty"`
}

// Logger owns one JSON Lines file for one transcription session.
type Logger struct {
	mu        sync.Mutex
	file      *os.File
	path      string
	sessionID string
	sequence  uint64
	closed    bool
}

// New creates a private-per-user log file in the supplied directory.
func New(directory string) (*Logger, error) {
	if directory == "" {
		return nil, errors.New("diagnostic log directory is required")
	}
	if err := os.MkdirAll(directory, 0700); err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	sessionID := now.Format("20060102T150405.000000000Z")
	path := filepath.Join(directory, "session-"+sessionID+".jsonl")
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		return nil, err
	}
	logger := &Logger{file: file, path: path, sessionID: sessionID}
	if err := logger.Record("session_started", map[string]any{"format": "jsonl"}); err != nil {
		_ = file.Close()
		return nil, err
	}
	return logger, nil
}

func (l *Logger) Path() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.path
}

func (l *Logger) SessionID() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.sessionID
}

// Record appends one structured event. Callers must never include credentials
// or raw audio. Long text fields are bounded to keep logs manageable.
func (l *Logger) Record(event string, fields map[string]any) error {
	if l == nil {
		return errors.New("diagnostic logger is nil")
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.recordLocked(event, fields)
}

func (l *Logger) recordLocked(event string, fields map[string]any) error {
	if l.closed || l.file == nil {
		return os.ErrClosed
	}
	l.sequence++
	record := Record{
		Timestamp: time.Now().UTC(),
		SessionID: l.sessionID,
		Sequence:  l.sequence,
		Event:     event,
		Fields:    boundFields(fields),
	}
	if err := json.NewEncoder(l.file).Encode(record); err != nil {
		l.sequence--
		return err
	}
	return nil
}

func boundFields(fields map[string]any) map[string]any {
	if fields == nil {
		return nil
	}
	bounded := make(map[string]any, len(fields))
	for key, value := range fields {
		if text, ok := value.(string); ok && len([]rune(text)) > maxRecordTextRunes {
			runes := []rune(text)
			bounded[key] = string(runes[:maxRecordTextRunes]) + " [обрезано]"
			continue
		}
		bounded[key] = value
	}
	return bounded
}

// Close writes the final event and closes the file. It is safe to call more than once.
func (l *Logger) Close() error {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return nil
	}
	if err := l.recordLocked("session_ended", nil); err != nil {
		_ = l.file.Close()
		l.closed = true
		return err
	}
	syncErr := l.file.Sync()
	closeErr := l.file.Close()
	l.closed = true
	if syncErr != nil {
		return syncErr
	}
	return closeErr
}
