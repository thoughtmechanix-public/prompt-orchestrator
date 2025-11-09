package groq

import (
	"github.com/carnellj/prompt-orchestrator/pkg/config"
	"github.com/carnellj/prompt-orchestrator/pkg/providers"
	"github.com/carnellj/prompt-orchestrator/pkg/providers/openai"
)

const (
	defaultBaseURL = "https://api.groq.com/openai"
	defaultModel   = "llama3-70b-8192"
)

// New constructs a Groq provider by reusing the OpenAI-compatible implementation.
func New(cfg config.ProviderConfig, opts ...providers.Option) (providers.Provider, error) {
	if cfg.Options == nil {
		cfg.Options = map[string]any{}
	}
	if _, ok := cfg.Options["base_url"]; !ok {
		cfg.Options["base_url"] = defaultBaseURL
	}
	if _, ok := cfg.Options["model"]; !ok {
		cfg.Options["model"] = defaultModel
	}
	return openai.New(cfg, opts...)
}

func init() {
	providers.Register("groq", New)
}
