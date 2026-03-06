package provider

import "context"

// Message represents a single message in a conversation.
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// LLMRequest holds the parameters for a completion request.
type LLMRequest struct {
	Model       string    `json:"model"`
	Messages    []Message `json:"messages"`
	MaxTokens   int       `json:"max_tokens,omitempty"`
	Temperature float64   `json:"temperature,omitempty"`
}

// LLMResponse holds the result of a non-streaming completion.
type LLMResponse struct {
	Content      string `json:"content"`
	Model        string `json:"model"`
	PromptTokens int    `json:"prompt_tokens"`
	OutputTokens int    `json:"output_tokens"`
}

// StreamChunk represents a single piece of a streaming response.
type StreamChunk struct {
	Delta string `json:"delta"`
	Done  bool   `json:"done"`
}

// LLMProvider is the interface that all LLM backends must implement.
type LLMProvider interface {
	Complete(ctx context.Context, req LLMRequest) (LLMResponse, error)
	Stream(ctx context.Context, req LLMRequest) (<-chan StreamChunk, error)
	Name() string
	Models() []string
}

// Compile-time interface compliance checks.
var _ LLMProvider = (*AnthropicProvider)(nil)
var _ LLMProvider = (*OpenAIProvider)(nil)
var _ LLMProvider = (*LocalProvider)(nil)
