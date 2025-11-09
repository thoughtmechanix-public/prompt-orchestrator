package config

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Config represents the root JSON configuration schema for the LLM framework.
type Config struct {
	Version   string           `json:"version"`
	Providers []ProviderConfig `json:"providers"`
	Requests  []RequestConfig  `json:"requests"`
}

// ProviderConfig contains the information required to instantiate a provider adapter.
type ProviderConfig struct {
	Name    string                 `json:"name"`
	Type    string                 `json:"type"`
	Auth    AuthConfig             `json:"auth"`
	Options map[string]any         `json:"options,omitempty"`
	Meta    map[string]interface{} `json:"meta,omitempty"`
}

// AuthConfig defines how authentication credentials should be resolved.
// Exactly one of Value or Env must be set.
type AuthConfig struct {
	Value string `json:"value,omitempty"`
	Env   string `json:"env,omitempty"`
}

// RequestConfig links prompts to providers and request options.
type RequestConfig struct {
	ID         string                 `json:"id"`
	Provider   string                 `json:"provider"`
	Prompt     PromptReference        `json:"prompt"`
	Parameters map[string]string      `json:"parameters,omitempty"`
	Options    map[string]any         `json:"options,omitempty"`
	Metadata   map[string]interface{} `json:"metadata,omitempty"`
}

// PromptReference describes where to source a prompt template.
// Exactly one of Inline or Path must be specified.
type PromptReference struct {
	Inline string `json:"inline,omitempty"`
	Path   string `json:"path,omitempty"`
}

// Option allows callers to customise config parsing behaviour.
type Option func(*options)

type options struct {
	baseDir      string
	expandEnv    bool
	requireAuth  bool
	validateOnly bool
}

// WithBaseDir sets the base directory for resolving relative prompt paths.
func WithBaseDir(dir string) Option {
	return func(o *options) {
		o.baseDir = dir
	}
}

// WithEnvExpansion enables ${VAR} substitution within string fields (default true).
func WithEnvExpansion(enabled bool) Option {
	return func(o *options) {
		o.expandEnv = enabled
	}
}

// WithAuthRequirement enforces that each provider has an auth configuration.
func WithAuthRequirement(required bool) Option {
	return func(o *options) {
		o.requireAuth = required
	}
}

// WithValidationOnly toggles validation-only mode. When true, fields that rely on I/O (like prompt files)
// are only checked for syntactic correctness, not existence.
func WithValidationOnly(enabled bool) Option {
	return func(o *options) {
		o.validateOnly = enabled
	}
}

// DefaultOptions returns the default parser options.
func DefaultOptions() options {
	return options{
		expandEnv: true,
	}
}

// Load reads configuration from disk and parses it into a Config struct.
func Load(ctx context.Context, path string, opts ...Option) (*Config, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open config: %w", err)
	}
	defer file.Close()

	data, err := io.ReadAll(file)
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}

	allOpts := append([]Option{WithBaseDir(filepath.Dir(path))}, opts...)
	return Parse(ctx, data, allOpts...)
}

// Parse converts raw JSON bytes into a Config struct, performing validation.
func Parse(ctx context.Context, data []byte, opts ...Option) (*Config, error) {
	o := DefaultOptions()
	for _, opt := range opts {
		opt(&o)
	}

	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("unmarshal config: %w", err)
	}

	if err := cfg.validate(o); err != nil {
		return nil, err
	}

	if o.expandEnv {
		if err := cfg.expandEnv(); err != nil {
			return nil, err
		}
	}

	if err := cfg.resolvePromptPaths(o); err != nil {
		return nil, err
	}

	return &cfg, nil
}

func (c *Config) validate(o options) error {
	if c.Version == "" {
		return errors.New("config: version is required")
	}

	if len(c.Providers) == 0 {
		return errors.New("config: at least one provider must be configured")
	}

	names := make(map[string]struct{}, len(c.Providers))
	for i := range c.Providers {
		p := &c.Providers[i]
		if p.Name == "" {
			return fmt.Errorf("config: provider #%d name is required", i)
		}
		if _, exists := names[p.Name]; exists {
			return fmt.Errorf("config: duplicate provider name %q", p.Name)
		}
		names[p.Name] = struct{}{}

		if p.Type == "" {
			return fmt.Errorf("config: provider %q type is required", p.Name)
		}

		if o.requireAuth && p.Auth.Env == "" && p.Auth.Value == "" {
			return fmt.Errorf("config: provider %q requires auth configuration", p.Name)
		}
		if p.Auth.Env != "" && p.Auth.Value != "" {
			return fmt.Errorf("config: provider %q auth must set either env or value, not both", p.Name)
		}
	}

	if len(c.Requests) == 0 {
		return errors.New("config: at least one request must be configured")
	}

	requestIDs := make(map[string]struct{}, len(c.Requests))
	for i := range c.Requests {
		r := &c.Requests[i]
		if r.ID == "" {
			return fmt.Errorf("config: request #%d id is required", i)
		}
		if _, exists := requestIDs[r.ID]; exists {
			return fmt.Errorf("config: duplicate request id %q", r.ID)
		}
		requestIDs[r.ID] = struct{}{}

		if r.Provider == "" {
			return fmt.Errorf("config: request %q provider is required", r.ID)
		}
		if _, ok := names[r.Provider]; !ok {
			return fmt.Errorf("config: request %q references unknown provider %q", r.ID, r.Provider)
		}

		if err := r.Prompt.validate(); err != nil {
			return fmt.Errorf("config: request %q prompt invalid: %w", r.ID, err)
		}
	}

	return nil
}

func (c *Config) expandEnv() error {
	for i := range c.Providers {
		p := &c.Providers[i]
		if p.Auth.Env != "" {
			val, ok := os.LookupEnv(p.Auth.Env)
			if !ok {
				return fmt.Errorf("config: env var %q not set for provider %q", p.Auth.Env, p.Name)
			}
			p.Auth.Value = val
			p.Auth.Env = ""
		} else if p.Auth.Value != "" {
			p.Auth.Value = expandString(p.Auth.Value)
		}

		for key, raw := range p.Options {
			if str, ok := raw.(string); ok {
				p.Options[key] = expandString(str)
			}
		}
	}

	for i := range c.Requests {
		req := &c.Requests[i]
		for key, value := range req.Parameters {
			req.Parameters[key] = expandString(value)
		}
		for key, raw := range req.Options {
			if str, ok := raw.(string); ok {
				req.Options[key] = expandString(str)
			}
		}
		if req.Prompt.Inline != "" {
			req.Prompt.Inline = expandString(req.Prompt.Inline)
		}
		if req.Prompt.Path != "" {
			req.Prompt.Path = expandString(req.Prompt.Path)
		}
	}

	return nil
}

func (c *Config) resolvePromptPaths(o options) error {
	if o.baseDir == "" || o.validateOnly {
		return nil
	}
	for i := range c.Requests {
		ref := &c.Requests[i].Prompt
		if ref.Path == "" {
			continue
		}
		if !filepath.IsAbs(ref.Path) {
			ref.Path = filepath.Join(o.baseDir, ref.Path)
			ref.Path = filepath.Clean(ref.Path)
		}
	}
	return nil
}

func (p PromptReference) validate() error {
	inline := strings.TrimSpace(p.Inline) != ""
	path := strings.TrimSpace(p.Path) != ""

	switch {
	case inline && path:
		return errors.New("prompt must specify either inline or path, not both")
	case !inline && !path:
		return errors.New("prompt must specify inline text or a path")
	default:
		return nil
	}
}

func expandString(v string) string {
	return os.Expand(v, func(key string) string {
		if key == "" {
			return ""
		}
		if val, ok := os.LookupEnv(key); ok {
			return val
		}
		return "${" + key + "}"
	})
}

// ResolveRequest returns the request configuration for the specified id.
func (c *Config) ResolveRequest(id string) (*RequestConfig, bool) {
	for i := range c.Requests {
		if c.Requests[i].ID == id {
			return &c.Requests[i], true
		}
	}
	return nil, false
}

// ProviderByName returns the provider configuration for the specified name.
func (c *Config) ProviderByName(name string) (*ProviderConfig, bool) {
	for i := range c.Providers {
		if c.Providers[i].Name == name {
			return &c.Providers[i], true
		}
	}
	return nil, false
}
