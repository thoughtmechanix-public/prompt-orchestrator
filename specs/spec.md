## Goal
- Provide a Golang framework that abstracts LLM provider integrations so developers can configure providers and prompts via JSON and execute requests without learning each provider’s API.

## Background
- Current GO projects need to talk to multiple LLM vendors; each requires unique authentication, payload formats, and response handling.
- Teams want to standardize integration while staying extensible for new LLM providers (OpenAI, Anthropic, CrewAI-backed endpoints, etc.).
- Cursor 2.0 will be the primary development environment; specification should align with Cursor workflows.

## Success Criteria
- Developers can define an LLM interaction (provider, model, prompt, options) in JSON and hydrate it into a Go struct.
- Minimal code changes required to add a new provider (implement interface, register provider).
- Library supports synchronous and streaming completions where providers allow it.
- Configuration-driven execution works across at least two providers (OpenAI-compatible API and CrewAI-managed endpoint).
- Working provider examples ship for Ollama and Groq, demonstrating end-to-end configuration and execution.

## Non-Goals
- Building a UI or CLI outside simple examples.
- Implementing rate limiting, retries across providers, or caching strategies for this iteration.
- Supporting non-LLM AI services (e.g., image generation) unless trivially compatible.

## User Stories
- As a GO developer, I load a JSON config describing provider credentials, request payload, and prompt, then call a single function to execute the request and get a typed response.
- As a principle engineer, I add a new provider adapter by implementing a shared interface and registering it without changing core orchestration.
- As DevOps, I can override configuration via environment variables or secrets at deploy time.
- As a tester, I can stub providers to run deterministic integration tests.

## Requirements
**Functional**
- Parse JSON config into typed Go structs (`ProviderConfig`, `PromptConfig`, `RequestOptions`).
- Expose primary API: `client := llm.NewClient(config)` and `resp, err := client.Execute(ctx, inputData)`.
- Support provider-specific request options (temperature, max tokens, format) via optional map.
- Provide streaming API: `stream, err := client.Stream(ctx)` with provider-specific streaming support.
- Include CrewAI-based provider integration following user preference for CrewAI workflows.
- Deliver reference implementations and documentation for Ollama (self-hosted) and Groq (cloud) providers.
- Allow default prompts plus runtime overrides (e.g., templating with `map[string]string` for variable substitution).

**Non-Functional**
- Idiomatic Go (1.22), zero external dependencies beyond standard library and approved HTTP client libraries.
- Pluggable logging interface (developer can inject logger).
- Unit and integration test coverage at ≥80% for core packages.
- Documentation hosted as Markdown under `docs/`.

## JSON Configuration Schema (Draft)
- `version`: schema version string.
- `providers`: array of provider configs.
  - `name`: identifier used in code.
  - `type`: `openai`, `anthropic`, `crew_ai_proxy`, etc.
  - `auth`: reference to env var or secret.
  - `options`: provider-specific key/values.
- `requests`: array mapping prompts to providers.
  - `id`: unique key.
  - `provider`: provider `name`.
  - `prompt`: path to prompt template or inline string.
  - `parameters`: map of templated variables.

## Architecture
- Packages:
  - `pkg/config`: JSON schema parsing, validation, env var expansion.
  - `pkg/providers`: base `Provider` interface (`Execute`, `Stream`, `Capabilities`).
  - `pkg/providers/openai`, `pkg/providers/anthropic`, `pkg/providers/crew`, `pkg/providers/ollama`, `pkg/providers/groq`: concrete implementations.
  - `pkg/client`: orchestrates request execution, templating, error handling.
  - `pkg/templates`: simple templating engine or integration with `text/template`.
- Provider registration pattern: map of provider type -> factory function.
- Use context for cancellation and deadlines; propagate across provider calls.
- Error model: structured errors with root cause and provider metadata.

## Extensibility Strategy
- Provider interface versioned; breaking changes require new interface version.
- Allow provider modules to declare capability flags (streaming, function calling).
- Expose hook system for request/response middleware (logging, metrics).

## Testing Strategy
- Unit tests with mocked HTTP clients per provider.
- Integration tests using replayed HTTP fixtures.
- Contract tests ensuring JSON schema and Go structs stay in sync.
- Example-based documentation tests to double as runnable samples.

## Tooling & Documentation
- Provide `cmd/example` CLI for smoke testing requests.\
- Auto-generate Go docs and publish to `docs/api.md`.
- Include README with quickstart and CrewAI configuration specifics.

## Recommended Cursor Workflow
- **Plan**: Use Cursor’s Spec-to-Code view to review this `spec.md` and break items into smaller tasks; create linked Todos.
- **Implement**: Leverage inline Ask to scaffold Go interfaces (`Provider`, `Client`), using Cursor’s partial file apply to avoid overwriting custom code.
- **Refine**: Use multi-file edit suggestions to propagate template changes to provider packages; rely on Cursor’s Git integration for diff reviews.
- **Test**: Run Go tests directly from Cursor terminal panels; use replay logs for provider mocks.
- **Document**: Use Cursor Markdown preview to iterate on docs before committing.

## Milestones
1. **Config & Structs**: Define JSON schema, parsing, validation with tests.
2. **Provider Interface**: Implement base interface and registration, stub providers.
3. **Provider Implementations**: Complete OpenAI-compatible, CrewAI, Ollama, and Groq adapters with runnable examples.
4. **Client Orchestration**: Build prompt templating, execution pathways, streaming.
5. **Examples & Docs**: Provide usage samples, README updates, test coverage validation.

## Open Questions
- Which providers (besides CrewAI-backed endpoints) need to ship in v1?
- Do we support tool/function calling in the initial scope?
- Should secrets be resolved only via env vars, or support external secret stores?

## Next Steps
- Confirm provider list and authentication mechanisms, with priority on Ollama and Groq credential flows.
- Finalize JSON schema and add validation rules.
- Kick off Milestone 1 tasks leveraging Cursor’s Todo and Live mode for pair programming.

