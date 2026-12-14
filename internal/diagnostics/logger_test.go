package diagnostics

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoggerWritesStructuredSessionAndCloses(t *testing.T) {
	logger, err := New(t.TempDir())
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	path := logger.Path()
	if err := logger.Record("transcript_result", map[string]any{
		"text": "Расскажите, как решали такую проблему?",
		"is_final": true,
	}); err != nil {
		t.Fatalf("Record() error = %v", err)
	}
	if err := logger.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	if err := logger.Close(); err != nil {
		t.Fatalf("second Close() error = %v", err)
	}

	file, err := os.Open(path)
	if err != nil {
		t.Fatalf("Open(%q) error = %v", path, err)
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	var events []string
	for scanner.Scan() {
		var record Record
		if err := json.Unmarshal(scanner.Bytes(), &record); err != nil {
			t.Fatalf("invalid JSONL record: %v", err)
		}
		if record.SessionID == "" || record.Sequence == 0 || record.Timestamp.IsZero() {
			t.Fatalf("missing record metadata: %+v", record)
		}
		events = append(events, record.Event)
	}
	if err := scanner.Err(); err != nil {
		t.Fatalf("scan log: %v", err)
	}
	if strings.Join(events, ",") != "session_started,transcript_result,session_ended" {
		t.Fatalf("events = %v", events)
	}
}

func TestLoggerBoundsLongText(t *testing.T) {
	logger, err := New(filepath.Join(t.TempDir(), "logs"))
	if err != nil {
		t.Fatal(err)
	}
	defer logger.Close()

	longText := strings.Repeat("я", maxRecordTextRunes+20)
	if err := logger.Record("transcript_result", map[string]any{"text": longText}); err != nil {
		t.Fatal(err)
	}
	file, err := os.ReadFile(logger.Path())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(file), longText) {
		t.Fatal("expected long text to be truncated")
	}
	if !strings.Contains(string(file), "[обрезано]") {
		t.Fatal("expected truncation marker")
	}
}
