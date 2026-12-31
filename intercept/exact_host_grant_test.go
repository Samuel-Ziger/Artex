package intercept

import (
	"testing"

	"github.com/BaaRai/NeuroArtex/db"
)

func TestExactHostGrantCoversOnlyItsName(t *testing.T) {
	grants := []db.ScopeEgress{{Kind: "exact_host", Value: "a.example.test"}}
	for _, tc := range []struct {
		host string
		want bool
	}{
		{"a.example.test", true},
		{"b.example.test", false},
		{"example.test", false},
		{"www.a.example.test", false},
	} {
		if got := scopeGrantCover(grants, &checkedTarget{Target: Target{Kind: TargetDomain, Host: tc.host}}); got != tc.want {
			t.Fatalf("exact egress grant for %s = %t, want %t", tc.host, got, tc.want)
		}
	}
}

func TestExactHostGrantPassesGateWithoutOverridingURLBlock(t *testing.T) {
	g := newGate(t)
	g.store.grants = []db.ScopeEgress{{Kind: "exact_host", Value: "a.example.test"}}
	g.store.rules = []db.AssetInterceptRule{{
		Kind: "exact_url", Pattern: "https://a.example.test/private", Enabled: true,
	}}
	g.res.set("a.example.test", "203.0.113.10")
	g.res.set("www.a.example.test", "203.0.113.11")

	g.passes("approved host", g.fetch("https://a.example.test/"))
	g.blocked("excluded URL on approved host", TargetRuleBlocked, g.fetch("https://a.example.test/private"))
	g.requests("child host needs its own approval", g.fetch("https://www.a.example.test/"))
}
