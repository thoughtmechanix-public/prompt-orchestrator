package crew

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/carnellj/prompt-orchestrator/pkg/config"
	"github.com/carnellj/prompt-orchestrator/pkg/providers"
)

func TestExecute(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("expected POST got %s", r.Method)
		}
		if r.Header.Get("Authorization") != "Bearer secret" {
			t.Fatalf("missing auth header")
		}
		var body crewRequest
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if body.CrewID != "crew-123" {
			t.Fatalf("unexpected crew id %s", body.CrewID)
		}
		if body.Input == "" {
			t.Fatalf("input empty")
		}
		_ = json.NewEncoder(w).Encode(crewResponse{
			RunID:  "run-1",
			Output: "result text",
			Model:  "crew-model",
		})
	}))
	defer server.Close()

	cfg := config.ProviderConfig{
		Name: "crew",
		Type: "crew_ai",
		Auth: config.AuthConfig{Value: "secret"},
		Options: map[string]any{
			"base_url": server.URL,
			"crew_id":  "crew-123",
		},
	}

	prov, err := New(cfg, providers.WithHTTPClient(server.Client()))
	if err != nil {
		t.Fatalf("new provider: %v", err)
	}

	resp, err := prov.Execute(context.Background(), &providers.Request{
		ID:         "req",
		Prompt:     "run task",
		Options:    map[string]any{"priority": "high"},
		Parameters: map[string]string{"var": "value"},
	})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if resp.Content != "result text" {
		t.Fatalf("unexpected content %q", resp.Content)
	}
}
