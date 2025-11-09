package ollama

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/carnellj/prompt-orchestrator/pkg/config"
	"github.com/carnellj/prompt-orchestrator/pkg/providers"
)

func TestExecute(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body ollamaRequest
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if body.Model != "llama3" {
			t.Fatalf("expected model llama3 got %s", body.Model)
		}
		if body.Stream {
			t.Fatalf("expected non-stream")
		}
		_ = json.NewEncoder(w).Encode(ollamaResponse{
			ID:       "resp",
			Model:    "llama3",
			Response: "hello world",
			Done:     true,
		})
	}))
	defer server.Close()

	cfg := config.ProviderConfig{
		Name: "ollama",
		Type: "ollama",
		Options: map[string]any{
			"base_url": server.URL,
		},
	}

	prov, err := New(cfg, providers.WithHTTPClient(server.Client()))
	if err != nil {
		t.Fatalf("new provider: %v", err)
	}

	resp, err := prov.Execute(context.Background(), &providers.Request{
		ID:     "req",
		Prompt: "Say hi",
	})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if resp.Content != "hello world" {
		t.Fatalf("unexpected content %q", resp.Content)
	}
}

func TestStream(t *testing.T) {
	server := newStreamingServer(t, []string{
		`{"response":"Hello","done":false}`,
		`{"response":" world","done":false}`,
		`{"response":"","done":true}`,
	})
	defer server.Close()

	cfg := config.ProviderConfig{
		Name: "ollama",
		Type: "ollama",
		Options: map[string]any{
			"base_url": server.URL,
		},
	}

	prov, err := New(cfg, providers.WithHTTPClient(server.Client()))
	if err != nil {
		t.Fatalf("new provider: %v", err)
	}

	stream, err := prov.Stream(context.Background(), &providers.Request{
		ID:     "req",
		Prompt: "Say hi",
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

func newStreamingServer(t *testing.T, payloads []string) *httptest.Server {
	handler := func(w http.ResponseWriter, r *http.Request) {
		flusher, ok := w.(http.Flusher)
		if !ok {
			t.Fatalf("flusher not supported")
		}
		writer := bufio.NewWriter(w)
		for _, payload := range payloads {
			_, _ = writer.WriteString(payload + "\n")
			writer.Flush()
			flusher.Flush()
			time.Sleep(5 * time.Millisecond)
		}
	}
	server := httptest.NewUnstartedServer(http.HandlerFunc(handler))
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	server.Listener = l
	server.Start()
	return server
}
