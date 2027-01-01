package agent

import (
	"testing"

	"github.com/Autumn-27/norma/llm"
)

// TestConfigFromOpenAICompatibleBaseURL locks the base-URL handling the
// "Custom OpenAI-compatible" profile preset relies on: a self-hosted or relayed
// endpoint is configured through the plain openai format, so ConfigFrom must
// keep a custom host untouched while tolerating the two shapes users paste from
// a provider's docs — a trailing slash and a full /chat/completions endpoint.
// The preset only pre-fills the form, so if this normalization regressed the
// preset would start producing dead profiles.
func TestConfigFromOpenAICompatibleBaseURL(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   string
		want string
	}{
		{"bare /v1 base", "https://gw.example/v1", "https://gw.example/v1"},
		{"trailing slash", "https://gw.example/v1/", "https://gw.example/v1"},
		{"full endpoint pasted", "https://gw.example/v1/chat/completions", "https://gw.example/v1"},
		{"full endpoint with trailing slash", "https://gw.example/v1/chat/completions/", "https://gw.example/v1"},
		{"surrounding whitespace", "  https://gw.example/v1  ", "https://gw.example/v1"},
		{"path-prefixed gateway", "https://gw.example/llm/openai/v1", "https://gw.example/llm/openai/v1"},
		{"host and port", "http://127.0.0.1:4000/v1", "http://127.0.0.1:4000/v1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := ConfigFrom("openai", "custom-model-name", tc.in, "sk-x", "")
			if c.Format != llm.FormatOpenAI {
				t.Fatalf("format=%v, want FormatOpenAI", c.Format)
			}
			if c.BaseURL != tc.want {
				t.Fatalf("base_url=%q, want %q", c.BaseURL, tc.want)
			}
			if c.Model != "custom-model-name" {
				t.Fatalf("model=%q, want the custom model preserved", c.Model)
			}
			if c.Provider() != "openai" {
				t.Fatalf("Provider()=%q, want openai", c.Provider())
			}
			if _, err := c.NewProvider(); err != nil {
				t.Fatalf("NewProvider: %v", err)
			}
		})
	}
}

// TestConfigFromOpenAIEmptyBaseURLKeepsPublicDefault pins the documented
// fallback the preset must not change: an openai profile saved without a base
// URL keeps today's behaviour and resolves against the SDK's public endpoint.
// Existing profiles depend on it, so the preset pre-fills a placeholder only
// and never writes a value.
//
// Note that this is also why the preset cannot by itself prevent a misconfigured
// self-hosted profile from reaching the public endpoint; see the follow-up filed
// against this behaviour.
func TestConfigFromOpenAIEmptyBaseURLKeepsPublicDefault(t *testing.T) {
	c := ConfigFrom("openai", "custom-model-name", "", "sk-x", "")
	if c.Format != llm.FormatOpenAI {
		t.Fatalf("format=%v, want FormatOpenAI", c.Format)
	}
	if c.BaseURL != "" {
		t.Fatalf("base_url=%q, want it left empty so the SDK default applies", c.BaseURL)
	}
	if c.Model != "custom-model-name" {
		t.Fatalf("model=%q, want the custom model preserved", c.Model)
	}
}

func TestMistralOpenAICompatibleEndpointRequiresExplicitRoute(t *testing.T) {
	for _, tc := range []struct {
		name, base string
		wantErr    bool
	}{
		{"missing", "", true},
		{"OpenAI default explicitly supplied", "https://api.openai.com/v1", true},
		{"Mistral native API", "https://api.mistral.ai/v1", true},
		{"Mistral OpenAI-compatible API", "https://api.mistral.ai/openai/v1", false},
		{"explicit compatible gateway", "https://gateway.example/v1", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := ConfigFrom("openai", "mistral-medium-3-5", tc.base, "mistral-key", "")
			_, err := cfg.NewProvider()
			if (err != nil) != tc.wantErr {
				t.Fatalf("NewProvider base=%q: err=%v, wantErr=%t", tc.base, err, tc.wantErr)
			}
		})
	}
	if _, err := ConfigFrom("openai", "ministral-14b-2512", "", "mistral-key", "").NewProvider(); err == nil {
		t.Fatal("Ministral model accepted an implicit OpenAI endpoint")
	}

	// OpenAI's historical empty-URL default and OpenRouter's explicit default
	// still work for their own provider routes.
	if _, err := ConfigFrom("openai", "gpt-4o", "", "openai-key", "").NewProvider(); err != nil {
		t.Fatalf("OpenAI default was blocked: %v", err)
	}
	if _, err := ConfigFrom("openrouter", "mistral-medium-3-5", "", "router-key", "").NewProvider(); err != nil {
		t.Fatalf("OpenRouter route was blocked: %v", err)
	}
}
