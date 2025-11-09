package llm_test

import (
	"context"
	"errors"
	"io"
	"sync"
	"testing"

	llm "github.com/carnellj/prompt-orchestrator/pkg/client"
	"github.com/carnellj/prompt-orchestrator/pkg/config"
	"github.com/carnellj/prompt-orchestrator/pkg/providers"
)

var (
	registerOnce sync.Once
	executedMu   sync.Mutex
	executedReq  *providers.Request
)

func registerTestProvider() {
	registerOnce.Do(func() {
		providers.Register("test", func(cfg config.ProviderConfig, _ ...providers.Option) (providers.Provider, error) {
			return &testProvider{
				supportStream: cfg.Options["stream"].(bool),
			}, nil
		})
	})
}

type testProvider struct {
	supportStream bool
}

func (p *testProvider) Execute(ctx context.Context, req *providers.Request) (*providers.Response, error) {
	executedMu.Lock()
	defer executedMu.Unlock()
	copyReq := *req
	executedReq = &copyReq
	return &providers.Response{
		Content:   req.Prompt,
		RequestID: req.ID,
		Provider:  req.ProviderCfg.Name,
	}, nil
}

func (p *testProvider) Stream(ctx context.Context, req *providers.Request) (providers.Stream, error) {
	if !p.supportStream {
		return nil, errors.New("streaming not supported")
	}
	chunks := []string{"chunk-1", "chunk-2"}
	return &stubStream{chunks: chunks}, nil
}

func (p *testProvider) Capabilities() providers.Capabilities {
	return providers.Capabilities{SupportsStreaming: p.supportStream}
}

type stubStream struct {
	chunks []string
	idx    int
}

func (s *stubStream) Recv() (*providers.StreamChunk, error) {
	if s.idx >= len(s.chunks) {
		return &providers.StreamChunk{Done: true}, nil
	}
	chunk := s.chunks[s.idx]
	s.idx++
	return &providers.StreamChunk{Content: chunk}, nil
}

func (s *stubStream) Close() error { return nil }

func TestExecuteRendersPromptAndMiddleware(t *testing.T) {
	registerTestProvider()
	cfg := &config.Config{
		Version: "1.0",
		Providers: []config.ProviderConfig{
			{
				Name: "stub",
				Type: "test",
				Options: map[string]any{
					"stream": true,
				},
			},
		},
		Requests: []config.RequestConfig{
			{
				ID:       "hello",
				Provider: "stub",
				Prompt:   config.PromptReference{Inline: "Hello {{.name}}"},
				Parameters: map[string]string{
					"name": "World",
				},
			},
		},
	}

	var middlewareCalled bool
	middleware := func(ctx context.Context, req *providers.Request, next llm.Handler) (*providers.Response, error) {
		middlewareCalled = true
		return next(ctx, req)
	}

	cl, err := llm.NewClient(cfg, llm.WithMiddleware(middleware))
	if err != nil {
		t.Fatalf("new client: %v", err)
	}

	resp, err := cl.Execute(context.Background(), "hello", llm.ExecuteInput{
		Parameters: map[string]string{"name": "Tester"},
	})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}

	if resp.Content != "Hello Tester" {
		t.Fatalf("unexpected content %q", resp.Content)
	}
	if !middlewareCalled {
		t.Fatalf("middleware not invoked")
	}

	executedMu.Lock()
	defer executedMu.Unlock()
	if executedReq == nil || executedReq.Parameters["name"] != "Tester" {
		t.Fatalf("parameters not merged: %+v", executedReq)
	}
}

func TestStream(t *testing.T) {
	registerTestProvider()
	cfg := &config.Config{
		Version: "1.0",
		Providers: []config.ProviderConfig{
			{
				Name: "stub",
				Type: "test",
				Options: map[string]any{
					"stream": true,
				},
			},
		},
		Requests: []config.RequestConfig{
			{
				ID:       "stream",
				Provider: "stub",
				Prompt:   config.PromptReference{Inline: "Stream test"},
			},
		},
	}

	cl, err := llm.NewClient(cfg)
	if err != nil {
		t.Fatalf("new client: %v", err)
	}

	stream, err := cl.Stream(context.Background(), "stream", llm.ExecuteInput{})
	if err != nil {
		t.Fatalf("stream: %v", err)
	}
	defer stream.Close()

	var received []string
	for {
		chunk, err := stream.Recv()
		if err != nil {
			if err == io.EOF {
				break
			}
			t.Fatalf("recv: %v", err)
		}
		if chunk.Done {
			break
		}
		received = append(received, chunk.Content)
	}

	if len(received) != 2 {
		t.Fatalf("expected 2 chunks got %d", len(received))
	}
}
