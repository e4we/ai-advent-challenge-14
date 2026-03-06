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

// LocalProvider implements LLMProvider for local LLM servers (Ollama, LMStudio).
type LocalProvider struct {
	baseURL  string
	format   string
	client   *http.Client
	delegate *OpenAIProvider
}

// NewLocal создаёт провайдер для локальных LLM-серверов.
// format определяет протокол:
//   - "ollama" — нативный Ollama API (/api/chat, NDJSON-стриминг), порт 11434
//   - "openai" — OpenAI-совместимый API (LMStudio и др.), порт 1234
//
// При format="openai" создаётся delegate (OpenAIProvider), которому делегируются
// все вызовы Complete/Stream. Таймаут увеличен до 300с (локальные модели медленнее).
func NewLocal(baseURL, format string) *LocalProvider {
	if baseURL == "" {
		switch format {
		case "openai":
			baseURL = "http://localhost:1234/v1"
		default:
			baseURL = "http://localhost:11434"
		}
	}
	baseURL = strings.TrimRight(baseURL, "/")

	p := &LocalProvider{
		baseURL: baseURL,
		format:  format,
		client:  &http.Client{Timeout: 300 * time.Second},
	}

	// Для OpenAI-совместимых серверов (LMStudio) делегируем в OpenAIProvider.
	// API-ключ пустой — локальные серверы обычно не требуют аутентификации.
	if format == "openai" {
		p.delegate = NewOpenAI("", baseURL)
	}

	return p
}

func (p *LocalProvider) Name() string { return "local-" + p.format }

func (p *LocalProvider) Models() []string {
	if p.delegate != nil {
		return p.delegate.Models()
	}
	return p.ollamaModels()
}

// Complete sends a non-streaming request, delegating to OpenAI or Ollama backend.
func (p *LocalProvider) Complete(ctx context.Context, req LLMRequest) (LLMResponse, error) {
	if p.delegate != nil {
		return p.delegate.Complete(ctx, req)
	}
	return p.ollamaComplete(ctx, req)
}

// Stream sends a streaming request, delegating to OpenAI or Ollama backend.
func (p *LocalProvider) Stream(ctx context.Context, req LLMRequest) (<-chan StreamChunk, error) {
	if p.delegate != nil {
		return p.delegate.Stream(ctx, req)
	}
	return p.ollamaStream(ctx, req)
}

// ollama API types

type ollamaMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type ollamaRequest struct {
	Model    string          `json:"model"`
	Messages []ollamaMessage `json:"messages"`
	Stream   bool            `json:"stream"`
}

type ollamaResponse struct {
	Message         ollamaMessage `json:"message"`
	Done            bool          `json:"done"`
	PromptEvalCount int           `json:"prompt_eval_count"`
	EvalCount       int           `json:"eval_count"`
}

type ollamaModelInfo struct {
	Name string `json:"name"`
}

type ollamaTagsResponse struct {
	Models []ollamaModelInfo `json:"models"`
}

// ollamaComplete отправляет синхронный запрос к Ollama API (/api/chat, stream=false).
// Формат Ollama: messages как массив {role, content}, ответ — единый JSON с message.content.
// Статистика токенов: prompt_eval_count (входные), eval_count (выходные).
func (p *LocalProvider) ollamaComplete(ctx context.Context, req LLMRequest) (LLMResponse, error) {
	msgs := make([]ollamaMessage, len(req.Messages))
	for i, m := range req.Messages {
		msgs[i] = ollamaMessage{Role: m.Role, Content: m.Content}
	}

	payload := ollamaRequest{
		Model:    req.Model,
		Messages: msgs,
		Stream:   false,
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return LLMResponse{}, fmt.Errorf("ollama: marshal request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL+"/api/chat", bytes.NewReader(body))
	if err != nil {
		return LLMResponse{}, fmt.Errorf("ollama: create request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := p.client.Do(httpReq)
	if err != nil {
		return LLMResponse{}, fmt.Errorf("ollama: send request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		errBody, _ := io.ReadAll(resp.Body)
		return LLMResponse{}, fmt.Errorf("ollama: HTTP %d: %s", resp.StatusCode, string(errBody))
	}

	var result ollamaResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return LLMResponse{}, fmt.Errorf("ollama: decode response: %w", err)
	}

	return LLMResponse{
		Content:      result.Message.Content,
		Model:        req.Model,
		PromptTokens: result.PromptEvalCount,
		OutputTokens: result.EvalCount,
	}, nil
}

// ollamaStream отправляет стриминговый запрос к Ollama API (/api/chat, stream=true).
// В отличие от SSE (Anthropic/OpenAI), Ollama использует NDJSON (Newline-Delimited JSON):
// каждая строка — отдельный JSON-объект с полями message.content и done.
// Когда done=true — поток завершён.
func (p *LocalProvider) ollamaStream(ctx context.Context, req LLMRequest) (<-chan StreamChunk, error) {
	msgs := make([]ollamaMessage, len(req.Messages))
	for i, m := range req.Messages {
		msgs[i] = ollamaMessage{Role: m.Role, Content: m.Content}
	}

	payload := ollamaRequest{
		Model:    req.Model,
		Messages: msgs,
		Stream:   true,
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("ollama: marshal request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL+"/api/chat", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("ollama: create request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := p.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("ollama: send request: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("ollama: HTTP %d", resp.StatusCode)
	}

	ch := make(chan StreamChunk)
	go func() {
		defer resp.Body.Close()
		defer close(ch)

		scanner := bufio.NewScanner(resp.Body)
		buf := make([]byte, 0, 64*1024)
		scanner.Buffer(buf, 1024*1024)

		// NDJSON: каждая строка — самостоятельный JSON.
		// Пустые строки пропускаем, ошибки парсинга игнорируем.
		for scanner.Scan() {
			line := scanner.Text()
			if line == "" {
				continue
			}

			var chunk ollamaResponse
			if err := json.Unmarshal([]byte(line), &chunk); err != nil {
				continue
			}

			if chunk.Done {
				ch <- StreamChunk{Done: true}
				return
			}

			if chunk.Message.Content != "" {
				ch <- StreamChunk{Delta: chunk.Message.Content}
			}
		}
	}()

	return ch, nil
}

// ollamaModels запрашивает список доступных моделей через Ollama API GET /api/tags.
// Возвращает имена моделей или nil при ошибке (таймаут 5с).
func (p *LocalProvider) ollamaModels() []string {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.baseURL+"/api/tags", nil)
	if err != nil {
		return nil
	}

	resp, err := p.client.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil
	}

	var tags ollamaTagsResponse
	if err := json.NewDecoder(resp.Body).Decode(&tags); err != nil {
		return nil
	}

	models := make([]string, len(tags.Models))
	for i, m := range tags.Models {
		models[i] = m.Name
	}
	return models
}
