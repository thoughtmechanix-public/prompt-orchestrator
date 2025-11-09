package llm

import (
	"net/http"

	"github.com/carnellj/prompt-orchestrator/pkg/logging"
	"github.com/carnellj/prompt-orchestrator/pkg/providers"
	"github.com/carnellj/prompt-orchestrator/pkg/templates"
)

// WithLogger injects a custom logger.
func WithLogger(logger logging.Logger) ClientOption {
	return func(o *clientOptions) {
		if logger != nil {
			o.logger = logger
		}
	}
}

// WithHTTPClient sets the HTTP client used by providers.
func WithHTTPClient(client *http.Client) ClientOption {
	return func(o *clientOptions) {
		if client != nil {
			o.httpClient = client
		}
	}
}

// WithTemplateEngine supplies a custom template engine.
func WithTemplateEngine(engine *templates.Engine) ClientOption {
	return func(o *clientOptions) {
		if engine != nil {
			o.engine = engine
		}
	}
}

// WithMiddleware appends request middlewares.
func WithMiddleware(mws ...Middleware) ClientOption {
	return func(o *clientOptions) {
		o.middlewares = append(o.middlewares, mws...)
	}
}

// WithStreamMiddleware appends streaming middlewares.
func WithStreamMiddleware(mws ...StreamMiddleware) ClientOption {
	return func(o *clientOptions) {
		o.streamMiddleware = append(o.streamMiddleware, mws...)
	}
}

// WithProvider augments the client with a preconstructed provider (useful for testing).
func WithProvider(name string, provider providers.Provider) ClientOption {
	return func(o *clientOptions) {
		if o.providers == nil {
			o.providers = make(map[string]providers.Provider)
		}
		if provider != nil {
			o.providers[name] = provider
		}
	}
}
