package config_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/carnellj/prompt-orchestrator/pkg/config"
)

func TestParseValidConfig(t *testing.T) {
	t.Setenv("API_KEY", "secret")
	json := `{
		"version": "1.0",
		"providers": [
			{
				"name": "openai",
				"type": "openai",
				"auth": {"env": "API_KEY"},
				"options": {"temperature": 0.7}
			}
		],
		"requests": [
			{
				"id": "summarize",
				"provider": "openai",
				"prompt": {"inline": "Summarize {{.input}}"},
				"parameters": {"input": "${INPUT_TEXT}"}
			}
		]
	}`

	t.Setenv("INPUT_TEXT", "this document")

	cfg, err := config.Parse(context.Background(), []byte(json))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	if cfg.Version != "1.0" {
		t.Fatalf("expected version 1.0 got %s", cfg.Version)
	}

	provider, ok := cfg.ProviderByName("openai")
	if !ok {
		t.Fatalf("provider not found")
	}
	if provider.Auth.Value != "secret" {
		t.Fatalf("expected auth value secret got %s", provider.Auth.Value)
	}

	req, ok := cfg.ResolveRequest("summarize")
	if !ok {
		t.Fatalf("request not found")
	}
	if req.Parameters["input"] != "this document" {
		t.Fatalf("unexpected parameter expansion: %s", req.Parameters["input"])
	}
}

func TestParseDuplicateProviders(t *testing.T) {
	json := `{
		"version": "1.0",
		"providers": [
			{"name": "openai", "type": "openai", "auth": {"value": "abc"}},
			{"name": "openai", "type": "openai", "auth": {"value": "def"}}
		],
		"requests": [
			{"id": "run", "provider": "openai", "prompt": {"inline": "hi"}}
		]
	}`

	_, err := config.Parse(context.Background(), []byte(json))
	if err == nil || !strings.Contains(err.Error(), "duplicate provider name") {
		t.Fatalf("expected duplicate provider error, got %v", err)
	}
}

func TestLoadResolvesPromptPaths(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.json")
	promptPath := filepath.Join(dir, "prompt.txt")

	if err := os.WriteFile(promptPath, []byte("hello"), 0o644); err != nil {
		t.Fatalf("write prompt: %v", err)
	}

	json := `{
		"version": "1.0",
		"providers": [
			{"name": "openai", "type": "openai", "auth": {"value": "abc"}}
		],
		"requests": [
			{"id": "run", "provider": "openai", "prompt": {"path": "prompt.txt"}}
		]
	}`
	if err := os.WriteFile(configPath, []byte(json), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := config.Load(context.Background(), configPath)
	if err != nil {
		t.Fatalf("load: %v", err)
	}

	req, ok := cfg.ResolveRequest("run")
	if !ok {
		t.Fatalf("request not found")
	}
	if req.Prompt.Path != promptPath {
		t.Fatalf("expected prompt path %s got %s", promptPath, req.Prompt.Path)
	}
}
