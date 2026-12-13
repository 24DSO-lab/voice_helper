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
