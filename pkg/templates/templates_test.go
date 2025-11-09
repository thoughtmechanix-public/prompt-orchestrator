package templates_test

import (
	"context"
	"os"
	"testing"

	"github.com/carnellj/prompt-orchestrator/pkg/templates"
)

func TestRenderString(t *testing.T) {
	engine := templates.NewEngine(nil)
	out, err := engine.RenderString(context.Background(), "Hello {{.name}}", map[string]string{"name": "World"})
	if err != nil {
		t.Fatalf("render string: %v", err)
	}
	if want := "Hello World"; out != want {
		t.Fatalf("expected %q, got %q", want, out)
	}
}

func TestRenderFile(t *testing.T) {
	engine := templates.NewEngine(nil)
	ctx := context.Background()
	tmplFile := t.TempDir() + "/template.tmpl"
	if err := os.WriteFile(tmplFile, []byte("Value: {{.val}}"), 0o644); err != nil {
		t.Fatalf("write tmpl: %v", err)
	}
	out, err := engine.RenderFile(ctx, tmplFile, map[string]string{"val": "123"})
	if err != nil {
		t.Fatalf("render file: %v", err)
	}
	if want := "Value: 123"; out != want {
		t.Fatalf("expected %q got %q", want, out)
	}
}
