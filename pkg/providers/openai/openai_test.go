package openai

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/carnellj/prompt-orchestrator/pkg/config"
	"github.com/carnellj/prompt-orchestrator/pkg/providers"
)

func TestExecute(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("expected POST got %s", r.Method)
		}
		if r.URL.Path != "/v1/chat/completions" {
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
		if auth := r.Header.Get("Authorization"); auth != "Bearer key" {
			t.Fatalf("expected auth header got %s", auth)
		}

		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if body["model"] != "gpt-test" {
			t.Fatalf("expected model gpt-test got %v", body["model"])
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"id": "resp_123",
			"model": "gpt-test",
			"choices": [{"message": {"role": "assistant", "content": "Hello back"}, "index": 0}],
			"usage": {"prompt_tokens": 5, "completion_tokens": 5, "total_tokens": 10}
		}`))
	}))
	defer server.Close()

	cfg := config.ProviderConfig{
		Name: "openai",
		Type: "openai",
		Auth: config.AuthConfig{Value: "key"},
		Options: map[string]any{
			"model":    "gpt-test",
			"base_url": server.URL,
		},
	}

	prov, err := New(cfg, providers.WithHTTPClient(server.Client()))
	if err != nil {
		t.Fatalf("new provider: %v", err)
	}

	resp, err := prov.Execute(context.Background(), &providers.Request{
		ID:     "demo",
		Prompt: "Hello",
	})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if resp.Content != "Hello back" {
		t.Fatalf("unexpected content %q", resp.Content)
	}
	if resp.Usage.TotalTokens != 10 {
		t.Fatalf("unexpected usage %+v", resp.Usage)
	}
}

func TestStream(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Fatalf("parse form: %v", err)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, ok := w.(http.Flusher)
		if !ok {
			t.Fatalf("expected flusher")
		}
		chunks := []string{
			`data: {"choices":[{"delta":{"content":"Hello"}}]}`,
			`data: {"choices":[{"delta":{"content":" world"}}]}`,
			`data: [DONE]`,
		}
		for _, chunk := range chunks {
			_, _ = w.Write([]byte(chunk + "\n\n"))
			flusher.Flush()
		}
	}))
	defer server.Close()

	cfg := config.ProviderConfig{
		Name: "openai",
		Type: "openai",
		Auth: config.AuthConfig{Value: "key"},
		Options: map[string]any{
			"base_url": server.URL,
			"model":    "gpt-test",
		},
	}

	prov, err := New(cfg, providers.WithHTTPClient(server.Client()))
	if err != nil {
		t.Fatalf("new provider: %v", err)
	}

	stream, err := prov.Stream(context.Background(), &providers.Request{
		ID:     "demo",
		Prompt: "Hello",
		Options: map[string]any{
			"temperature": 0.3,
		},
	})
	if err != nil {
		t.Fatalf("stream: %v", err)
	}
	defer stream.Close()

	var builder strings.Builder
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
		builder.WriteString(chunk.Content)
	}

	if builder.String() != "Hello world" {
		t.Fatalf("unexpected stream content %q", builder.String())
	}
}
