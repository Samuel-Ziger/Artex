package server

import (
	"testing"

	"github.com/BaaRai/NeuroArtex/sandbox"
)

func TestSandboxNetworkDenyRuleClosesURLPathByHost(t *testing.T) {
	for _, tc := range []struct {
		kind, pattern string
		want          sandbox.DenyRule
		all           bool
	}{
		{"exact_url", "https://App.Example.com/private", sandbox.DenyRule{Kind: "exact_domain", Pattern: "app.example.com"}, false},
		{"exact_url", "http://192.0.2.8/private", sandbox.DenyRule{Kind: "exact_ip", Pattern: "192.0.2.8"}, false},
		{"exact_url", "/private", sandbox.DenyRule{}, true},
		{"fuzzy_url", "/private", sandbox.DenyRule{}, true},
		{"fuzzy_ip", "192.0.2", sandbox.DenyRule{}, true},
		{"exact_domain", "other.example.com", sandbox.DenyRule{Kind: "exact_domain", Pattern: "other.example.com"}, false},
	} {
		got, all := sandboxNetworkDenyRule(tc.kind, tc.pattern)
		if got != tc.want || all != tc.all {
			t.Errorf("%s %q: got %+v all=%v, want %+v all=%v", tc.kind, tc.pattern, got, all, tc.want, tc.all)
		}
	}
}
