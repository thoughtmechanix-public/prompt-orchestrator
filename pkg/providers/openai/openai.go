package openai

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
	"sync"

	"github.com/carnellj/prompt-orchestrator/pkg/config"
	"github.com/carnellj/prompt-orchestrator/pkg/logging"
	"github.com/carnellj/prompt-orchestrator/pkg/providers"
)

const (
	defaultBaseURL = "https://api.openai.com"
	chatEndpoint   = "/v1/chat/completions"
)

// Provider implements the providers.Provider interface for OpenAI-compatible APIs.
type Provider struct {
	apiKey string
	model  string
	url    string

	client *http.Client
	logger logging.Logger
}

func init() {
	providers.Register("openai", New)
	providers.Register("openai_compatible", New)
}

// New constructs a Provider from configuration.
func New(cfg config.ProviderConfig, opts ...providers.Option) (providers.Provider, error) {
	if cfg.Auth.Value == "" {
		return nil, errors.New("openai: auth value is required")
	}

	cfgOpts := providers.ApplyFactoryOptions(opts...)

	model, _ := cfg.Options["model"].(string)
	if model == "" {
		model = "gpt-4o-mini"
	}

	baseURL := defaultBaseURL
	if u, ok := cfg.Options["base_url"].(string); ok && u != "" {
		baseURL = strings.TrimRight(u, "/")
	}

	return &Provider{
		apiKey: cfg.Auth.Value,
		model:  model,
		url:    baseURL + chatEndpoint,
		client: cfgOpts.Client,
		logger: cfgOpts.Logger,
	}, nil
}

// Execute submits a chat completion request.
func (p *Provider) Execute(ctx context.Context, req *providers.Request) (*providers.Response, error) {
	payload, err := p.buildPayload(req, false)
	if err != nil {
		return nil, err
	}

	httpReq, err := p.newRequest(ctx, payload)
	if err != nil {
		return nil, err
	}

	resp, err := p.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("openai: http request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("openai: status %d: %s", resp.StatusCode, string(body))
	}

	var apiResp chatResponse
	if err := json.NewDecoder(resp.Body).Decode(&apiResp); err != nil {
		return nil, fmt.Errorf("openai: decode response: %w", err)
	}

	content := apiResp.FirstContent()
	return &providers.Response{
		ID:        apiResp.ID,
		Content:   content,
		Model:     apiResp.Model,
		Provider:  "openai",
		RequestID: req.ID,
		Usage: providers.Usage{
			InputTokens:  apiResp.Usage.PromptTokens,
			OutputTokens: apiResp.Usage.CompletionTokens,
			TotalTokens:  apiResp.Usage.TotalTokens,
		},
		Metadata: map[string]any{
			"choices": len(apiResp.Choices),
		},
	}, nil
}

// Stream initiates a streaming request.
func (p *Provider) Stream(ctx context.Context, req *providers.Request) (providers.Stream, error) {
	if !p.Capabilities().SupportsStreaming {
		return nil, errors.New("openai: streaming not supported")
	}
	payload, err := p.buildPayload(req, true)
	if err != nil {
		return nil, err
	}

	httpReq, err := p.newRequest(ctx, payload)
	if err != nil {
		return nil, err
	}

	resp, err := p.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("openai: http request failed: %w", err)
	}

	if resp.StatusCode >= 400 {
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("openai: stream status %d: %s", resp.StatusCode, string(body))
	}

	return newStream(resp.Body, p.logger), nil
}

// Capabilities advertises streaming support.
func (p *Provider) Capabilities() providers.Capabilities {
	return providers.Capabilities{SupportsStreaming: true}
}

func (p *Provider) buildPayload(req *providers.Request, stream bool) ([]byte, error) {
	if req == nil {
		return nil, errors.New("openai: request is nil")
	}
	body := chatRequest{
		Model: p.model,
		Messages: []chatMessage{
			{Role: "user", Content: req.Prompt},
		},
		Stream: stream,
	}

	if temperature, ok := asFloat(req.Options["temperature"]); ok {
		body.Temperature = temperature
	}
	if maxTokens, ok := asInt(req.Options["max_tokens"]); ok {
		body.MaxTokens = maxTokens
	}
	if format, ok := req.Options["response_format"].(string); ok && format != "" {
		body.ResponseFormat = responseFormat{Type: format}
	}
	if model, ok := req.Options["model"].(string); ok && model != "" {
		body.Model = model
	}

	return json.Marshal(body)
}

func (p *Provider) newRequest(ctx context.Context, payload []byte) (*http.Request, error) {
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, p.url, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+p.apiKey)
	return httpReq, nil
}

func asFloat(v any) (float64, bool) {
	switch val := v.(type) {
	case float64:
		return val, true
	case float32:
		return float64(val), true
	case int:
		return float64(val), true
	case json.Number:
		f, err := val.Float64()
		return f, err == nil
	default:
		return 0, false
	}
}

func asInt(v any) (int, bool) {
	switch val := v.(type) {
	case float64:
		return int(val), true
	case float32:
		return int(val), true
	case int:
		return val, true
	case json.Number:
		i, err := val.Int64()
		return int(i), err == nil
	default:
		return 0, false
	}
}

type chatRequest struct {
	Model          string         `json:"model"`
	Messages       []chatMessage  `json:"messages"`
	Temperature    float64        `json:"temperature,omitempty"`
	MaxTokens      int            `json:"max_tokens,omitempty"`
	Stream         bool           `json:"stream,omitempty"`
	ResponseFormat responseFormat `json:"response_format,omitempty"`
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type responseFormat struct {
	Type string `json:"type"`
}

type chatResponse struct {
	ID      string           `json:"id"`
	Model   string           `json:"model"`
	Choices []chatRespChoice `json:"choices"`
	Usage   usage            `json:"usage"`
}

type chatRespChoice struct {
	Index        int          `json:"index"`
	FinishReason string       `json:"finish_reason"`
	Message      chatMessage  `json:"message"`
	Delta        *chatMessage `json:"delta,omitempty"`
}

type usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

func (c chatResponse) FirstContent() string {
	for _, choice := range c.Choices {
		if choice.Message.Content != "" {
			return choice.Message.Content
		}
	}
	return ""
}

type streamSession struct {
	scanner *bufio.Scanner
	body    io.ReadCloser
	logger  logging.Logger

	errOnce sync.Once
	err     error
	done    bool
}

func newStream(body io.ReadCloser, logger logging.Logger) providers.Stream {
	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 0, 1024), 1024*1024)
	return &streamSession{
		scanner: scanner,
		body:    body,
		logger:  logger,
	}
}

func (s *streamSession) Recv() (*providers.StreamChunk, error) {
	if s.done {
		return nil, io.EOF
	}
	for s.scanner.Scan() {
		line := strings.TrimSpace(s.scanner.Text())
		if line == "" || !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "[DONE]" {
			s.done = true
			return &providers.StreamChunk{Done: true}, nil
		}
		var resp chatResponse
		if err := json.Unmarshal([]byte(data), &resp); err != nil {
			return nil, fmt.Errorf("openai: parse stream chunk: %w", err)
		}
		content := resp.FirstContent()
		if content == "" && len(resp.Choices) > 0 && resp.Choices[0].Delta != nil {
			content = resp.Choices[0].Delta.Content
		}
		return &providers.StreamChunk{
			Content: content,
		}, nil
	}

	if err := s.scanner.Err(); err != nil {
		return nil, err
	}
	s.done = true
	return nil, io.EOF
}

func (s *streamSession) Close() error {
	s.errOnce.Do(func() {
		s.err = s.body.Close()
	})
	return s.err
}

// Expose ApplyFactoryOptions for internal providers.
var _ providers.Provider = (*Provider)(nil)
