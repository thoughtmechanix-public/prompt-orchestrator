## Prompt Manager

Prompt Manager is a Go 1.22 framework that normalises access to multiple Large Language Model (LLM) providers. Developers describe providers, prompts, and execution options in JSON, then hydrate the configuration into strongly typed Go structures for synchronous or streaming requests. The library emphasises extensibility—adding a provider requires implementing a single interface and registering a factory.

### Features
- JSON-driven configuration parsing with validation, environment expansion, and normalized prompt paths.
- Prompt templating engine supporting inline content, external files, and custom function maps.
- Runtime client that renders prompts, merges overrides, caches providers, and exposes execute/stream APIs.
- Per-request prompt overrides alongside runtime parameter and provider option merging.
- Request and stream middleware pipelines plus client options for custom loggers, HTTP clients, and template engines.
- Pluggable provider registry with built-in adapters for OpenAI-compatible APIs, CrewAI, Groq, and Ollama streaming.
- Example CLI for smoke testing requests, toggling streaming, timeouts, and overrides.

### Quickstart
1. **Install**
   ```bash
   go get github.com/carnellj/prompt-orchestrator
   ```
2. **Author configuration** (see `docs/config-example.json`):
   ```json
   {
     "version": "1.0",
     "providers": [
       {
         "name": "crew",
         "type": "crew_ai",
         "auth": { "env": "CREW_API_KEY" },
         "options": { "crew_id": "crew-123" }
       }
     ],
     "requests": [
       {
         "id": "triage",
         "provider": "crew",
         "prompt": { "path": "docs/prompts/triage.tmpl" },
         "parameters": { "severity": "medium" }
       }
     ]
   }
   ```
3. **Execute in Go**
   ```go
   cfg, _ := config.Load(ctx, "config.json")
   client, _ := llm.NewClient(cfg)
   resp, _ := client.Execute(ctx, "triage", llm.ExecuteInput{
       Parameters: map[string]string{"severity": "high"},
   })
   fmt.Println(resp.Content)
   ```

### CrewAI Notes
- Configure a `crew_ai` provider with `crew_id`, `base_url` (defaults to `https://api.crewai.com`), and an API key in `auth.env`.
- CrewAI currently exposes synchronous execution; streaming requests will return an error until the upstream API supports it.

### Example CLI
Compile and run the `cmd/example` binary to execute configured requests without writing additional code:
```bash
go run ./cmd/example \
  -config docs/config-example.json \
  -request crew-summary \
  -param ticket=1234
```

### Documentation
- `docs/api.md` summarises package APIs and extension points.
- Additional prompt templates and configuration samples live in `docs/`.


