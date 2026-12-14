// Package llm contains provider-neutral interfaces and clients for language models.
package llm

import "context"

// Message is a provider-neutral chat message.
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// Provider generates a completion from a sequence of chat messages.
type Provider interface {
	Complete(ctx context.Context, messages []Message) (string, error)
}

// MaxTokenCompleter is an optional provider capability for tasks that need a
// larger completion budget than ordinary hint generation.
type MaxTokenCompleter interface {
	CompleteWithMaxTokens(ctx context.Context, messages []Message, maxTokens int) (string, error)
}


// StreamCompleter is an optional provider capability for incremental completions.
// Implementations must stop reading promptly when ctx is cancelled.
type StreamCompleter interface {
	StreamComplete(ctx context.Context, messages []Message, onDelta func(string)) error
}
