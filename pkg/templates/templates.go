package templates

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"text/template"
)

// Engine provides utilities to render prompt templates using Go's text/template package.
type Engine struct {
	funcs template.FuncMap
}

// NewEngine creates a new Engine with the supplied template functions.
func NewEngine(funcs template.FuncMap) *Engine {
	return &Engine{funcs: funcs}
}

// RenderString renders an inline template string with provided parameters.
func (e *Engine) RenderString(ctx context.Context, tmpl string, params map[string]string) (string, error) {
	if tmpl == "" {
		return "", fmt.Errorf("template: inline content is empty")
	}
	t, err := template.New("inline").Funcs(e.safeFuncMap()).Parse(tmpl)
	if err != nil {
		return "", fmt.Errorf("template: parse inline: %w", err)
	}
	return executeTemplate(ctx, t, params)
}

// RenderFile loads the template from the provided file path and renders it with params.
func (e *Engine) RenderFile(ctx context.Context, path string, params map[string]string) (string, error) {
	if path == "" {
		return "", fmt.Errorf("template: path is empty")
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("template: read file %s: %w", path, err)
	}
	t, err := template.New(path).Funcs(e.safeFuncMap()).Parse(string(content))
	if err != nil {
		return "", fmt.Errorf("template: parse file %s: %w", path, err)
	}
	return executeTemplate(ctx, t, params)
}

func (e *Engine) safeFuncMap() template.FuncMap {
	if e == nil || e.funcs == nil {
		return template.FuncMap{}
	}
	return e.funcs
}

func executeTemplate(ctx context.Context, tmpl *template.Template, params map[string]string) (string, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return "", err
		}
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, params); err != nil {
		return "", fmt.Errorf("template: execute: %w", err)
	}
	return buf.String(), nil
}
