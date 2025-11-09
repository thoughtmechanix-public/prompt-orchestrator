package crew

import (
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
	defaultBaseURL = "https://api.crewai.com"
	runEndpoint    = "/v1/crew/run"
)

// Provider integrates CrewAI-managed endpoints.
type Provider struct {
	baseURL string
	crewID  string
	apiKey  string

	client *http.Client
	logger logging.Logger
}

func init() {
	providers.Register("crew_ai_proxy", New)
	providers.Register("crew_ai", New)
}

// New creates a CrewAI provider using configuration.
func New(cfg config.ProviderConfig, opts ...providers.Option) (providers.Provider, error) {
	if cfg.Auth.Value == "" {
		return nil, errors.New("crew: auth value is required")
	}

	crewID, _ := cfg.Options["crew_id"].(string)
	if crewID == "" {
		return nil, errors.New("crew: crew_id option is required")
	}

	baseURL := defaultBaseURL
	if u, ok := cfg.Options["base_url"].(string); ok && u != "" {
		baseURL = strings.TrimRight(u, "/")
	}

	factoryOpts := providers.ApplyFactoryOptions(opts...)

	return &Provider{
		baseURL: baseURL + runEndpoint,
		crewID:  crewID,
		apiKey:  cfg.Auth.Value,
		client:  factoryOpts.Client,
		logger:  factoryOpts.Logger,
	}, nil
}

// Execute runs a CrewAI workflow synchronously.
func (p *Provider) Execute(ctx context.Context, req *providers.Request) (*providers.Response, error) {
	payload := crewRequest{
		CrewID:     p.crewID,
		Input:      req.Prompt,
		Parameters: req.Parameters,
		Overrides:  req.Options,
	}

	buf, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("crew: marshal request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL, bytes.NewReader(buf))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+p.apiKey)

	resp, err := p.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("crew: http request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("crew: status %d: %s", resp.StatusCode, string(body))
	}

	var apiResp crewResponse
	if err := json.NewDecoder(resp.Body).Decode(&apiResp); err != nil {
		return nil, fmt.Errorf("crew: decode response: %w", err)
	}

	return &providers.Response{
		ID:        apiResp.RunID,
		Content:   apiResp.Output,
		Model:     apiResp.Model,
		Provider:  "crew_ai",
		RequestID: req.ID,
		Metadata:  apiResp.Metadata,
	}, nil
}

// Stream is not currently supported for CrewAI.
func (p *Provider) Stream(ctx context.Context, req *providers.Request) (providers.Stream, error) {
	return nil, errors.New("crew: streaming not supported")
}

func (p *Provider) Capabilities() providers.Capabilities {
	return providers.Capabilities{SupportsStreaming: false}
}

type crewRequest struct {
	CrewID     string            `json:"crew_id"`
	Input      string            `json:"input"`
	Parameters map[string]string `json:"parameters,omitempty"`
	Overrides  map[string]any    `json:"overrides,omitempty"`
}

type crewResponse struct {
	RunID    string         `json:"run_id"`
	Output   string         `json:"output"`
	Model    string         `json:"model,omitempty"`
	Metadata map[string]any `json:"metadata,omitempty"`
}

var _ providers.Provider = (*Provider)(nil)
