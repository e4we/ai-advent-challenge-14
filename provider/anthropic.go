package provider

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// AnthropicProvider implements LLMProvider for the Anthropic Messages API.
type AnthropicProvider struct {
	apiKey  string
	baseURL string
	client  *http.Client
}

// NewAnthropic creates a new Anthropic provider with the given API key.
func NewAnthropic(apiKey string) *AnthropicProvider {
	return &AnthropicProvider{
		apiKey:  apiKey,
		baseURL: "https://api.anthropic.com/v1",
		client:  &http.Client{Timeout: 120 * time.Second},
	}
}

func (p *AnthropicProvider) Name() string { return "anthropic" }

func (p *AnthropicProvider) Models() []string {
	return []string{"claude-sonnet-4-20250514", "claude-haiku-4-5-20251001"}
}

// extractSystem separates a system message from the rest of the messages.
// Anthropic requires system as a top-level field, not inside messages.
func extractSystem(messages []Message) (string, []Message) {
	if len(messages) > 0 && messages[0].Role == "system" {
		return messages[0].Content, messages[1:]
	}
	return "", messages
}

// anthropic API types

type anthropicContent struct {
	Type string `json:"type"`
	Text string `json:"text,omitempty"`
}

type anthropicUsage struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
}

type anthropicRequest struct {
	Model     string           `json:"model"`
	Messages  []Message        `json:"messages"`
	System    string           `json:"system,omitempty"`
	MaxTokens int              `json:"max_tokens"`
	Stream    bool             `json:"stream,omitempty"`
}

type anthropicResponse struct {
	Content []anthropicContent `json:"content"`
	Model   string             `json:"model"`
	Usage   anthropicUsage     `json:"usage"`
}

type anthropicDelta struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type anthropicSSEEvent struct {
	Type  string         `json:"type"`
	Delta anthropicDelta `json:"delta"`
}

// doRequest отправляет HTTP POST к Anthropic API с нужными заголовками.
// Заголовки: x-api-key (аутентификация), anthropic-version (версия API).
// При ошибке HTTP читает тело ответа для диагностики.
func (p *AnthropicProvider) doRequest(ctx context.Context, body []byte, stream bool) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL+"/messages", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("anthropic: create request: %w", err)
	}
	req.Header.Set("x-api-key", p.apiKey)
	req.Header.Set("anthropic-version", "2023-06-01")
	req.Header.Set("content-type", "application/json")

	resp, err := p.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("anthropic: send request: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		defer resp.Body.Close()
		errBody, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("anthropic: HTTP %d: %s", resp.StatusCode, string(errBody))
	}

	return resp, nil
}

// Complete отправляет синхронный (не стриминговый) запрос к Anthropic Messages API.
// Формат запроса: system — отдельное top-level поле (не внутри messages).
// Ответ содержит массив content блоков; собираем только текстовые (type="text").
func (p *AnthropicProvider) Complete(ctx context.Context, req LLMRequest) (LLMResponse, error) {
	// Anthropic API требует system-сообщение отдельно от массива messages.
	system, msgs := extractSystem(req.Messages)

	maxTokens := req.MaxTokens
	if maxTokens == 0 {
		maxTokens = 4096
	}

	payload := anthropicRequest{
		Model:     req.Model,
		Messages:  msgs,
		System:    system,
		MaxTokens: maxTokens,
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return LLMResponse{}, fmt.Errorf("anthropic: marshal request: %w", err)
	}

	resp, err := p.doRequest(ctx, body, false)
	if err != nil {
		return LLMResponse{}, err
	}
	defer resp.Body.Close()

	var result anthropicResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return LLMResponse{}, fmt.Errorf("anthropic: decode response: %w", err)
	}

	// Ответ Anthropic содержит массив content-блоков (text, image и т.д.).
	// Нас интересуют только текстовые блоки — собираем их в одну строку.
	var text strings.Builder
	for _, c := range result.Content {
		if c.Type == "text" {
			text.WriteString(c.Text)
		}
	}

	return LLMResponse{
		Content:      text.String(),
		Model:        result.Model,
		PromptTokens: result.Usage.InputTokens,
		OutputTokens: result.Usage.OutputTokens,
	}, nil
}

// Stream отправляет стриминговый запрос к Anthropic Messages API.
// Ответ приходит в формате SSE (Server-Sent Events): каждая строка начинается
// с "data: " и содержит JSON-объект с типом события.
// Ключевые типы событий:
//   - content_block_delta — фрагмент текста (delta.text)
//   - message_stop — конец сообщения
//
// Горутина читает SSE-поток, отправляет чанки в канал и закрывает его по завершении.
func (p *AnthropicProvider) Stream(ctx context.Context, req LLMRequest) (<-chan StreamChunk, error) {
	system, msgs := extractSystem(req.Messages)

	maxTokens := req.MaxTokens
	if maxTokens == 0 {
		maxTokens = 4096
	}

	payload := anthropicRequest{
		Model:     req.Model,
		Messages:  msgs,
		System:    system,
		MaxTokens: maxTokens,
		Stream:    true,
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("anthropic: marshal request: %w", err)
	}

	resp, err := p.doRequest(ctx, body, true)
	if err != nil {
		return nil, err
	}

	ch := make(chan StreamChunk)
	go func() {
		defer resp.Body.Close()
		defer close(ch)

		// Буфер 64KB начальный, до 1MB max — SSE-строки могут быть длинными.
		scanner := bufio.NewScanner(resp.Body)
		buf := make([]byte, 0, 64*1024)
		scanner.Buffer(buf, 1024*1024)

		for scanner.Scan() {
			line := scanner.Text()
			// SSE-формат: строки "event: ...", "data: ...", пустые строки.
			// Нас интересуют только строки с "data: ".
			if !strings.HasPrefix(line, "data: ") {
				continue
			}
			data := strings.TrimPrefix(line, "data: ")

			var event anthropicSSEEvent
			if err := json.Unmarshal([]byte(data), &event); err != nil {
				continue
			}

			switch event.Type {
			case "content_block_delta":
				// Фрагмент текста — отправляем в канал для вывода пользователю.
				ch <- StreamChunk{Delta: event.Delta.Text}
			case "message_stop":
				// Конец сообщения — сигнализируем завершение.
				ch <- StreamChunk{Done: true}
				return
			}
		}
	}()

	return ch, nil
}
