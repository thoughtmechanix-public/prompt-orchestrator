package ollama

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/carnellj/prompt-orchestrator/pkg/config"
	"github.com/carnellj/prompt-orchestrator/pkg/logging"
	"github.com/carnellj/prompt-orchestrator/pkg/providers"
)

const (
	defaultBaseURL = "http://localhost:11434"
	generatePath   = "/api/generate"
)

// Provider integrates with local Ollama instances.
type Provider struct {
	baseURL string
	model   string
	client  *http.Client
	logger  logging.Logger
}

func init() {
	providers.Register("ollama", New)
}

// New constructs an Ollama provider.
func New(cfg config.ProviderConfig, opts ...providers.Option) (providers.Provider, error) {
	if cfg.Options == nil {
		cfg.Options = map[string]any{}
	}

	model, _ := cfg.Options["model"].(string)
	if model == "" {
		model = "llama3"
	}

	baseURL := defaultBaseURL
	if u, ok := cfg.Options["base_url"].(string); ok && u != "" {
		baseURL = strings.TrimRight(u, "/")
	}

	options := providers.ApplyFactoryOptions(opts...)

	return &Provider{
		baseURL: baseURL + generatePath,
		model:   model,
		client:  options.Client,
		logger:  options.Logger,
	}, nil
}

// Execute performs a non-streaming Ollama generate request.
func (p *Provider) Execute(ctx context.Context, req *providers.Request) (*providers.Response, error) {
	payload := p.buildPayload(req, false)
	httpReq, err := p.newRequest(ctx, payload)
	if err != nil {
		return nil, err
	}

	resp, err := p.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("ollama: http request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("ollama: status %d: %s", resp.StatusCode, string(body))
	}

	var output ollamaResponse
	if err := json.NewDecoder(resp.Body).Decode(&output); err != nil {
		return nil, fmt.Errorf("ollama: decode response: %w", err)
	}

	return &providers.Response{
		ID:        output.ID,
		Content:   output.Response,
		Model:     output.Model,
		Provider:  "ollama",
		RequestID: req.ID,
		Metadata: map[string]any{
			"done": output.Done,
		},
	}, nil
}

// Stream performs a streaming Ollama request.
func (p *Provider) Stream(ctx context.Context, req *providers.Request) (providers.Stream, error) {
	payload := p.buildPayload(req, true)
	httpReq, err := p.newRequest(ctx, payload)
	if err != nil {
		return nil, err
	}

	resp, err := p.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("ollama: http request failed: %w", err)
	}

	if resp.StatusCode >= 400 {
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("ollama: stream status %d: %s", resp.StatusCode, string(body))
	}

	return newStream(resp.Body, p.logger), nil
}

func (p *Provider) Capabilities() providers.Capabilities {
	return providers.Capabilities{SupportsStreaming: true}
}

func (p *Provider) buildPayload(req *providers.Request, stream bool) []byte {
	body := ollamaRequest{
		Model:   p.model,
		Prompt:  req.Prompt,
		Stream:  stream,
		Options: req.Options,
	}
	if model, ok := req.Options["model"].(string); ok && model != "" {
		body.Model = model
	}
	if format, ok := req.Options["format"].(string); ok && format != "" {
		body.Format = format
	}
	buf, _ := json.Marshal(body)
	return buf
}

func (p *Provider) newRequest(ctx context.Context, payload []byte) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	return req, nil
}

type ollamaRequest struct {
	Model   string         `json:"model"`
	Prompt  string         `json:"prompt"`
	Stream  bool           `json:"stream"`
	Format  string         `json:"format,omitempty"`
	Options map[string]any `json:"options,omitempty"`
}

type ollamaResponse struct {
	ID       string         `json:"id"`
	Model    string         `json:"model"`
	Response string         `json:"response"`
	Done     bool           `json:"done"`
	Metadata map[string]any `json:"metadata,omitempty"`
}

type streamSession struct {
	reader *bufio.Reader
	body   io.ReadCloser
	logger logging.Logger
	done   bool
}

func newStream(body io.ReadCloser, logger logging.Logger) providers.Stream {
	return &streamSession{
		reader: bufio.NewReader(body),
		body:   body,
		logger: logger,
	}
}

func (s *streamSession) Recv() (*providers.StreamChunk, error) {
	if s.done {
		return nil, io.EOF
	}
	line, err := s.reader.ReadBytes('\n')
	if err != nil {
		if errors.Is(err, io.EOF) {
			s.done = true
			return nil, io.EOF
		}
		return nil, err
	}

	line = bytes.TrimSpace(line)
	if len(line) == 0 {
		return s.Recv()
	}
	var resp ollamaResponse
	if err := json.Unmarshal(line, &resp); err != nil {
		return nil, fmt.Errorf("ollama: parse stream chunk: %w", err)
	}
	if resp.Done {
		s.done = true
		return &providers.StreamChunk{Done: true}, nil
	}
	return &providers.StreamChunk{
		Content:  resp.Response,
		Metadata: resp.Metadata,
	}, nil
}

func (s *streamSession) Close() error {
	return s.body.Close()
}

var _ providers.Provider = (*Provider)(nil)
