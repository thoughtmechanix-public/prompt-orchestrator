package providers

import (
	"context"
	"errors"
	"testing"

	"github.com/carnellj/prompt-orchestrator/pkg/config"
)

type mockProvider struct{}

func (m mockProvider) Execute(ctx context.Context, req *Request) (*Response, error) { return nil, nil }
func (m mockProvider) Stream(ctx context.Context, req *Request) (Stream, error) {
	return nil, errors.New("no stream")
}
func (m mockProvider) Capabilities() Capabilities { return Capabilities{} }

func TestRegisterAndInstantiate(t *testing.T) {
	Register("mock", func(cfg config.ProviderConfig, _ ...Option) (Provider, error) {
		return mockProvider{}, nil
	})

	prov, err := Instantiate(config.ProviderConfig{Type: "mock"})
	if err != nil {
		t.Fatalf("instantiate: %v", err)
	}
	if prov == nil {
		t.Fatalf("provider is nil")
	}
}
