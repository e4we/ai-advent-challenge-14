package provider

import (
	"context"
	"errors"
	"testing"
)

// MockProvider implements LLMProvider for testing.
type MockProvider struct {
	CompleteFunc func(context.Context, LLMRequest) (LLMResponse, error)
	StreamFunc   func(context.Context, LLMRequest) (<-chan StreamChunk, error)
	NameFunc     func() string
	ModelsFunc   func() []string
}

var _ LLMProvider = (*MockProvider)(nil)

func (m *MockProvider) Complete(ctx context.Context, req LLMRequest) (LLMResponse, error) {
	return m.CompleteFunc(ctx, req)
}
func (m *MockProvider) Stream(ctx context.Context, req LLMRequest) (<-chan StreamChunk, error) {
	return m.StreamFunc(ctx, req)
}
func (m *MockProvider) Name() string    { return m.NameFunc() }
func (m *MockProvider) Models() []string { return m.ModelsFunc() }

func TestMockProvider_Complete(t *testing.T) {
	t.Parallel()
	mp := &MockProvider{
		CompleteFunc: func(_ context.Context, _ LLMRequest) (LLMResponse, error) {
			return LLMResponse{Content: "hello"}, nil
		},
		NameFunc:   func() string { return "mock" },
		ModelsFunc: func() []string { return []string{"test-model"} },
	}

	resp, err := mp.Complete(context.Background(), LLMRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Content != "hello" {
		t.Errorf("got %q, want %q", resp.Content, "hello")
	}
}

func TestMockProvider_Error(t *testing.T) {
	t.Parallel()
	mp := &MockProvider{
		CompleteFunc: func(_ context.Context, _ LLMRequest) (LLMResponse, error) {
			return LLMResponse{}, errors.New("api error")
		},
	}

	_, err := mp.Complete(context.Background(), LLMRequest{})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestMockProvider_ContextCancel(t *testing.T) {
	t.Parallel()
	mp := &MockProvider{
		CompleteFunc: func(ctx context.Context, _ LLMRequest) (LLMResponse, error) {
			if err := ctx.Err(); err != nil {
				return LLMResponse{}, err
			}
			return LLMResponse{Content: "ok"}, nil
		},
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := mp.Complete(ctx, LLMRequest{})
	if err == nil {
		t.Fatal("expected error from cancelled context")
	}
}
