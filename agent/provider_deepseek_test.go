package agent

import "testing"

func TestConfigFromDeepSeek(t *testing.T) {
	c := ConfigFrom("deepseek", "", "https://api.deepseek.com/chat/completions", "test-key", "")
	if c.Provider() != "deepseek" || c.Model != "deepseek-flash" || c.BaseURL != "https://api.deepseek.com" {
		t.Fatalf("configuração DeepSeek incorreta: provider=%s model=%s base=%s", c.Provider(), c.Model, c.BaseURL)
	}
	if _, err := c.NewProvider(); err != nil {
		t.Fatalf("construir provider: %v", err)
	}
}
