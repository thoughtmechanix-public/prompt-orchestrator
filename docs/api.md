## API Overview

### Package `pkg/config`
- `config.Load(ctx, path)` and `config.Parse(ctx, data)` hydrate JSON into `config.Config`.
- `Config.ProviderByName(name)` / `Config.ResolveRequest(id)` expose lookups.
- `ProviderConfig` stores provider metadata, authentication, and options.
- `RequestConfig` binds prompts to a provider; prompts may be inline or file-based.
- Environment variable interpolation occurs automatically for `auth.env`, `parameters`, and any string-valued option.

### Package `pkg/providers`
- `providers.Provider` defines `Execute`, `Stream`, and `Capabilities`.
- Register adapters with `providers.Register(type, factory)`.
- Helpers: `providers.Instantiate(cfg, options...)`, `providers.WithLogger(logger)`, `providers.WithHTTPClient(client)`.
- Built-in adapters:
  - `openai`: OpenAI-compatible chat completions with streaming via Server-Sent Events.
  - `crew_ai`: CrewAI workflow runner (synchronous).
  - `ollama`: Local Ollama `generate` endpoint with JSON streaming.
  - `groq`: Groq OpenAI-compatible wrapper.

### Package `pkg/client` (imported as `llm`)
- `llm.NewClient(cfg, options...)` creates a client using shared HTTP client, logger, and templating engine.
- `Client.Execute(ctx, requestID, ExecuteInput)` renders prompts, merges parameters/options, and dispatches to the configured provider through middleware.
- `Client.Stream(ctx, requestID, ExecuteInput)` initiates streaming where supported.
- Middleware interfaces:
  - `type Middleware func(ctx context.Context, req *providers.Request, next Handler) (*providers.Response, error)`
  - `type StreamMiddleware func(ctx context.Context, req *providers.Request, next StreamHandler) (providers.Stream, error)`
- Options: `WithLogger`, `WithHTTPClient`, `WithTemplateEngine`, `WithMiddleware`, `WithStreamMiddleware`.

### Package `pkg/templates`
- `templates.NewEngine(funcMap)` returns a renderer wrapping `text/template`.
- `RenderString` and `RenderFile` hydrate inline or file templates with `map[string]string` values.

### Logging
- Package `pkg/logging` exposes a minimal `Logger` interface with a default STDOUT/STDERR implementation. Inject your own logger via `llm.WithLogger`.

### Extending Providers
1. Implement the `providers.Provider` interface.
2. Register the adapter with `providers.Register("your_type", New)`.
3. Accept `providers.Option`s (`WithLogger`, `WithHTTPClient`) to reuse shared infrastructure.
4. Add configuration schema details under `docs/` and tests under the corresponding `pkg/providers/<type>` package.

### Testing
- Each provider includes unit tests that mock HTTP interactions.
- The client exposes a `WithProvider` option to inject test doubles.
- Integration tests can leverage the same JSON configurations used by production deployments, ensuring parity between documentation and runtime behaviour.


