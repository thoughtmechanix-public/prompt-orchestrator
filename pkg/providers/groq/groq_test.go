package groq

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/carnellj/prompt-orchestrator/pkg/config"
	"github.com/carnellj/prompt-orchestrator/pkg/providers"
)

func TestNew(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{
			"id": "resp",
			"model": "llama3-70b-8192",
			"choices": [{"message": {"role": "assistant", "content": "hi"}}],
			"usage": {"prompt_tokens": 1, "completion_tokens": 1, "total_tokens": 2}
		}`))
	}))
	defer server.Close()

	cfg := config.ProviderConfig{
		Name: "groq",
		Type: "groq",
		Auth: config.AuthConfig{Value: "key"},
		Options: map[string]any{
			"base_url": server.URL,
		},
	}

	prov, err := New(cfg, providers.WithHTTPClient(server.Client()))
	if err != nil {
		t.Fatalf("new: %v", err)
	}

	resp, err := prov.Execute(context.Background(), &providers.Request{Prompt: "hello"})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if resp.Content != "hi" {
		t.Fatalf("unexpected content %q", resp.Content)
	}
}
