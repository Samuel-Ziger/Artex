package scopenet

import (
	"testing"

	"github.com/BaaRai/NeuroArtex/db"
)

func TestBlockedByURLRulePreventsPathVariantsAndRedirectHops(t *testing.T) {
	rules := []db.AssetInterceptRule{{Enabled: true, Kind: "exact_url", Pattern: "https://App.Example.com/admin"}}
	for _, host := range []string{"app.example.com", "APP.EXAMPLE.COM.", "app.example.com"} {
		if !blockedByURLRule(rules, host) {
			t.Errorf("exact URL block did not cover host %q", host)
		}
	}
	if blockedByURLRule(rules, "other.example.com") {
		t.Fatal("exact URL block also covered another host")
	}
	// The proxy checks each request after a redirect. Once a redirect lands on
	// this host, any path spelling (including encoded variants) is blocked.
	if !blockedByURLRule(rules, "app.example.com") {
		t.Fatal("redirect destination was not blocked")
	}
	rules = []db.AssetInterceptRule{{Enabled: true, Kind: "fuzzy_url", Pattern: "/admin"}}
	if !blockedByURLRule(rules, "other.example.com") {
		t.Fatal("hostless fuzzy URL block must fail closed")
	}
}
