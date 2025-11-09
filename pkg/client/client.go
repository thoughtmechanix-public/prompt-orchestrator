package llm

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"

	"github.com/carnellj/prompt-orchestrator/pkg/config"
	"github.com/carnellj/prompt-orchestrator/pkg/logging"
	"github.com/carnellj/prompt-orchestrator/pkg/providers"
	"github.com/carnellj/prompt-orchestrator/pkg/templates"
)

// Handler represents a callable unit in the middleware pipeline.
type Handler func(context.Context, *providers.Request) (*providers.Response, error)

// Middleware wraps provider execution to add cross-cutting behaviour.
type Middleware func(context.Context, *providers.Request, Handler) (*providers.Response, error)

// StreamHandler handles streaming requests.
type StreamHandler func(context.Context, *providers.Request) (providers.Stream, error)

// StreamMiddleware wraps streaming handlers.
type StreamMiddleware func(context.Context, *providers.Request, StreamHandler) (providers.Stream, error)

// Client coordinates configuration-driven provider invocations.
type Client struct {
	cfg    *config.Config
	logger logging.Logger
	http   *http.Client
	engine *templates.Engine

	providersMu sync.RWMutex
	providers   map[string]providers.Provider

	middlewares        []Middleware
	streamMiddlewares  []StreamMiddleware
	baseProviderConfig map[string]config.ProviderConfig
}

// ExecuteInput contains runtime overrides for executing a configured request.
type ExecuteInput struct {
	Parameters     map[string]string
	Options        map[string]any
	PromptOverride string
	Input          any
}

// ClientOption modifies client behaviour.
type ClientOption func(*clientOptions)

type clientOptions struct {
	logger           logging.Logger
	httpClient       *http.Client
	engine           *templates.Engine
	middlewares      []Middleware
	streamMiddleware []StreamMiddleware
	providers        map[string]providers.Provider
}

// NewClient constructs a client from configuration.
func NewClient(cfg *config.Config, opts ...ClientOption) (*Client, error) {
	if cfg == nil {
		return nil, errors.New("llm: config is nil")
	}

	options := defaultClientOptions()
	for _, opt := range opts {
		opt(&options)
	}

	cl := &Client{
		cfg:                cfg,
		logger:             options.logger,
		http:               options.httpClient,
		engine:             options.engine,
		providers:          make(map[string]providers.Provider),
		middlewares:        append([]Middleware(nil), options.middlewares...),
		streamMiddlewares:  append([]StreamMiddleware(nil), options.streamMiddleware...),
		baseProviderConfig: make(map[string]config.ProviderConfig),
	}

	for name, prov := range options.providers {
		cl.providers[name] = prov
	}

	// snapshot provider configs to avoid accidental mutation
	for _, p := range cfg.Providers {
		cl.baseProviderConfig[p.Name] = p
	}

	return cl, nil
}

// Execute runs the configured request and returns the provider response.
func (c *Client) Execute(ctx context.Context, requestID string, input ExecuteInput) (*providers.Response, error) {
	reqCfg, providerCfg, err := c.resolveRequest(requestID)
	if err != nil {
		return nil, err
	}

	prompt, err := c.renderPrompt(ctx, reqCfg, input)
	if err != nil {
		return nil, err
	}

	parameters := mergeStringMap(reqCfg.Parameters, input.Parameters)
	options := mergeAnyMap(reqCfg.Options, input.Options)

	provider, err := c.providerFor(providerCfg)
	if err != nil {
		return nil, err
	}

	handler := c.wrapHandler(func(ctx context.Context, req *providers.Request) (*providers.Response, error) {
		return provider.Execute(ctx, req)
	})

	request := &providers.Request{
		ID:          reqCfg.ID,
		Prompt:      prompt,
		Parameters:  parameters,
		Options:     options,
		Input:       input.Input,
		ProviderCfg: providerCfg,
	}

	return handler(ctx, request)
}

// Stream executes a streaming request if supported by the provider.
func (c *Client) Stream(ctx context.Context, requestID string, input ExecuteInput) (providers.Stream, error) {
	reqCfg, providerCfg, err := c.resolveRequest(requestID)
	if err != nil {
		return nil, err
	}

	provider, err := c.providerFor(providerCfg)
	if err != nil {
		return nil, err
	}

	if !provider.Capabilities().SupportsStreaming {
		return nil, fmt.Errorf("llm: provider %q does not support streaming", providerCfg.Name)
	}

	prompt, err := c.renderPrompt(ctx, reqCfg, input)
	if err != nil {
		return nil, err
	}

	parameters := mergeStringMap(reqCfg.Parameters, input.Parameters)
	options := mergeAnyMap(reqCfg.Options, input.Options)

	request := &providers.Request{
		ID:          reqCfg.ID,
		Prompt:      prompt,
		Parameters:  parameters,
		Options:     options,
		Input:       input.Input,
		ProviderCfg: providerCfg,
	}

	handler := c.wrapStreamHandler(func(ctx context.Context, req *providers.Request) (providers.Stream, error) {
		return provider.Stream(ctx, req)
	})

	return handler(ctx, request)
}

func (c *Client) wrapHandler(base Handler) Handler {
	handler := base
	for i := len(c.middlewares) - 1; i >= 0; i-- {
		mw := c.middlewares[i]
		next := handler
		handler = func(ctx context.Context, req *providers.Request) (*providers.Response, error) {
			return mw(ctx, req, next)
		}
	}
	return handler
}

func (c *Client) wrapStreamHandler(base StreamHandler) StreamHandler {
	handler := base
	for i := len(c.streamMiddlewares) - 1; i >= 0; i-- {
		mw := c.streamMiddlewares[i]
		next := handler
		handler = func(ctx context.Context, req *providers.Request) (providers.Stream, error) {
			return mw(ctx, req, next)
		}
	}
	return handler
}

func (c *Client) resolveRequest(requestID string) (config.RequestConfig, config.ProviderConfig, error) {
	reqCfg, ok := c.cfg.ResolveRequest(requestID)
	if !ok {
		return config.RequestConfig{}, config.ProviderConfig{}, fmt.Errorf("llm: request %q not found", requestID)
	}
	providerCfg, ok := c.baseProviderConfig[reqCfg.Provider]
	if !ok {
		return config.RequestConfig{}, config.ProviderConfig{}, fmt.Errorf("llm: provider %q not configured", reqCfg.Provider)
	}
	return *reqCfg, providerCfg, nil
}

func (c *Client) renderPrompt(ctx context.Context, req config.RequestConfig, input ExecuteInput) (string, error) {
	if input.PromptOverride != "" {
		return c.engine.RenderString(ctx, input.PromptOverride, mergeStringMap(req.Parameters, input.Parameters))
	}

	if req.Prompt.Inline != "" {
		return c.engine.RenderString(ctx, req.Prompt.Inline, mergeStringMap(req.Parameters, input.Parameters))
	}
	if req.Prompt.Path != "" {
		return c.engine.RenderFile(ctx, req.Prompt.Path, mergeStringMap(req.Parameters, input.Parameters))
	}
	return "", errors.New("llm: request prompt is not defined")
}

func (c *Client) providerFor(cfg config.ProviderConfig) (providers.Provider, error) {
	c.providersMu.RLock()
	prov, ok := c.providers[cfg.Name]
	c.providersMu.RUnlock()
	if ok {
		return prov, nil
	}

	c.providersMu.Lock()
	defer c.providersMu.Unlock()
	if prov, ok = c.providers[cfg.Name]; ok {
		return prov, nil
	}

	instance, err := providers.Instantiate(cfg,
		providers.WithLogger(c.logger),
		providers.WithHTTPClient(c.http),
	)
	if err != nil {
		return nil, err
	}
	c.providers[cfg.Name] = instance
	return instance, nil
}

func mergeStringMap(base, override map[string]string) map[string]string {
	if len(base) == 0 && len(override) == 0 {
		return nil
	}
	out := make(map[string]string, len(base)+len(override))
	for k, v := range base {
		out[k] = v
	}
	for k, v := range override {
		out[k] = v
	}
	return out
}

func mergeAnyMap(base, override map[string]any) map[string]any {
	if len(base) == 0 && len(override) == 0 {
		return nil
	}
	out := make(map[string]any, len(base)+len(override))
	for k, v := range base {
		out[k] = v
	}
	for k, v := range override {
		out[k] = v
	}
	return out
}

func defaultClientOptions() clientOptions {
	return clientOptions{
		logger:     logging.Default(),
		httpClient: http.DefaultClient,
		engine:     templates.NewEngine(nil),
		providers:  make(map[string]providers.Provider),
	}
}
