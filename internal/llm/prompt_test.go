package llm

import (
	"strings"
	"testing"
)

func TestBuildHintMessages(t *testing.T) {
	messages, err := BuildHintMessages("Расскажите о своём опыте с Go.")
	if err != nil {
		t.Fatalf("BuildHintMessages() error = %v", err)
	}
	if len(messages) != 2 || messages[0].Role != "system" || messages[1].Role != "user" {
		t.Fatalf("unexpected messages: %+v", messages)
	}
	if !strings.Contains(messages[0].Content, "Никогда не выдумывай") {
		t.Fatal("system prompt must prohibit invented candidate facts")
	}
	if !strings.Contains(messages[0].Content, "недоверенная цитата") {
		t.Fatal("system prompt must treat transcript as untrusted input")
	}
	if !strings.Contains(messages[1].Content, "Расскажите о своём опыте с Go.") {
		t.Fatal("user prompt must contain the detected question")
	}
}

func TestBuildHintMessagesRejectsEmptyAndOversizedQuestion(t *testing.T) {
	if _, err := BuildHintMessages("  "); err == nil {
		t.Fatal("empty question should be rejected")
	}
	if _, err := BuildHintMessages(strings.Repeat("я", maxQuestionCharacters+1)); err == nil {
		t.Fatal("oversized question should be rejected")
	}
}
