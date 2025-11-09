package providers

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"

	"github.com/carnellj/prompt-orchestrator/pkg/config"
	"github.com/carnellj/prompt-orchestrator/pkg/logging"
)

// Request encapsulates the information necessary for a provider invocation.
type Request struct {
	ID          string
	Prompt      string
	Parameters  map[string]string
	Options     map[string]any
	Input       any
	ProviderCfg config.ProviderConfig
}

// Response contains the content and metadata produced by a provider.
type Response struct {
	ID        string
	Content   string
	Metadata  map[string]any
	Provider  string
	Model     string
	Usage     Usage
	Raw       []byte
	Err       error
	RequestID string
}

// Usage reports token accounting (where providers support it).
type Usage struct {
	InputTokens  int
	OutputTokens int
	TotalTokens  int
}

// Stream describes a streaming completion session.
type Stream interface {
	Recv() (*StreamChunk, error)
	Close() error
}

// StreamChunk represents a single piece of streamed content.
type StreamChunk struct {
	Content  string
	Metadata map[string]any
	Err      error
	Done     bool
}

// Provider defines the interface implemented by all LLM provider adapters.
type Provider interface {
	Execute(ctx context.Context, req *Request) (*Response, error)
	Stream(ctx context.Context, req *Request) (Stream, error)
	Capabilities() Capabilities
}

// Capabilities advertises optional behaviour supported by a provider.
type Capabilities struct {
	SupportsStreaming bool
	SupportsFunctions bool
}

// Factory constructs a Provider from configuration and injected dependencies.
type Factory func(cfg config.ProviderConfig, opts ...Option) (Provider, error)

// Option configures provider construction.
type Option func(*factoryOptions)

// FactoryOptions expose common dependencies resolved during provider construction.
type FactoryOptions struct {
	Logger logging.Logger
	Client *http.Client
}

type factoryOptions struct {
	logger logging.Logger
	client *http.Client
}

var (
	registryMu sync.RWMutex
	registry   = map[string]Factory{}
)

// Register associates a provider type with a factory.
func Register(providerType string, factory Factory) {
	registryMu.Lock()
	defer registryMu.Unlock()
	registry[providerType] = factory
}

// GetFactory retrieves a provider factory.
func GetFactory(providerType string) (Factory, bool) {
	registryMu.RLock()
	defer registryMu.RUnlock()
	f, ok := registry[providerType]
	return f, ok
}

// WithLogger injects a custom logger.
func WithLogger(logger logging.Logger) Option {
	return func(o *factoryOptions) {
		o.logger = logger
	}
}

// WithHTTPClient injects a custom HTTP client.
func WithHTTPClient(client *http.Client) Option {
	return func(o *factoryOptions) {
		o.client = client
	}
}

// Instantiate constructs a provider based on configuration.
func Instantiate(cfg config.ProviderConfig, opts ...Option) (Provider, error) {
	if cfg.Type == "" {
		return nil, errors.New("provider instantiate: type is required")
	}
	factory, ok := GetFactory(cfg.Type)
	if !ok {
		return nil, fmt.Errorf("provider instantiate: type %q is not registered", cfg.Type)
	}
	return factory(cfg, opts...)
}

// applyFactoryOptions is a helper for provider constructors.
func applyFactoryOptions(opts []Option) factoryOptions {
	result := factoryOptions{
		logger: logging.Default(),
		client: http.DefaultClient,
	}
	for _, opt := range opts {
		opt(&result)
	}
	return result
}

// ApplyFactoryOptions exposes resolved options for use in provider constructors.
func ApplyFactoryOptions(opts ...Option) FactoryOptions {
	internal := applyFactoryOptions(opts)
	return FactoryOptions{
		Logger: internal.logger,
		Client: internal.client,
	}
}
