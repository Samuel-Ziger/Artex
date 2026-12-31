package db

import "testing"

func TestPrepareEngagementScopeKeepsExactHostsAndExclusions(t *testing.T) {
	prepared, err := PrepareEngagementScope(
		[]string{"api.example.com", "*.example.com", "https://shop.example.com/", "192.0.2.10", "198.51.100.0/24"},
		[]string{"admin.example.com", "*.third.example.com"},
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(prepared.Scopes) != 5 || len(prepared.Rules) != 7 || len(prepared.In) != 5 || len(prepared.Out) != 2 {
		t.Fatalf("unexpected prepared scope: %+v", prepared)
	}
	if prepared.Scopes[0].Kind != "subdomain" || prepared.Scopes[0].Domain != "api.example.com" {
		t.Fatalf("exact subdomain widened: %+v", prepared.Scopes[0])
	}
	if !prepared.Scopes[0].ApprovedByOperator || prepared.Scopes[0].Source != "manual" {
		t.Fatalf("initial scope is not an operator-approved egress grant: %+v", prepared.Scopes[0])
	}
	if prepared.Rules[1].Kind != "domain_suffix" || prepared.Rules[1].Pattern != "example.com" {
		t.Fatalf("wildcard not bounded: %+v", prepared.Rules[1])
	}
	if prepared.Rules[5].Action != "block" || prepared.Rules[5].Pattern != "admin.example.com" {
		t.Fatalf("exclusion missing: %+v", prepared.Rules[5])
	}
}

func TestPrepareEngagementScopeRejectsInvalidTargets(t *testing.T) {
	for _, target := range []string{"*", "*.192.0.2.1", "not a domain", "0.0.0.0/0", "prod-*.example.com", "https://example.com/private", "example.com/private", "https://example.com/?token=1", "https://example.com:8443/"} {
		if _, err := PrepareEngagementScope([]string{target}, nil); err == nil {
			t.Errorf("accepted invalid target %q", target)
		}
	}
}

func TestPrepareEngagementScopeRejectsPathExclusionWithoutBlockingWholeHost(t *testing.T) {
	if _, err := PrepareEngagementScope([]string{"example.com"}, []string{"https://example.com/admin/*"}); err == nil {
		t.Fatal("path exclusion was accepted but host-only rules would block or allow the wrong surface")
	}
}

func TestEngagementAllowRulesDoNotExpandDomainScope(t *testing.T) {
	prepared, err := PrepareEngagementScope([]string{"api.example.com", "*.other.example.com"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	allow := make([]AssetInterceptRule, 0, len(prepared.Rules))
	for _, r := range prepared.Rules {
		allow = append(allow, AssetInterceptRule{Enabled: r.Enabled, Kind: r.Kind, Pattern: r.Pattern})
	}
	for _, test := range []struct {
		host    string
		allowed bool
	}{
		{"api.example.com", true},
		{"example.com", false},
		{"another.example.com", false},
		{"x.other.example.com", true},
		// *.X maps to a domain_suffix rule, which is apex-inclusive: the base
		// domain other.example.com is in scope too, matching the intercept layer.
		{"other.example.com", true},
		{"x.other.example.com.attacker.test", false},
	} {
		decision := EvaluateAssetGate(nil, allow, []string{test.host}, nil, nil)
		if decision.Allowed != test.allowed {
			t.Errorf("host %q: allowed=%v, want %v", test.host, decision.Allowed, test.allowed)
		}
	}
	asset := &Asset{Domain: "another.example.com", RootDomain: "example.com"}
	domains, ips, urls := asset.interceptCandidates()
	if EvaluateAssetGate(nil, allow, domains, ips, urls).Allowed {
		t.Fatal("root-domain metadata widened exact-host allow rule")
	}
	service := &Asset{RootDomain: "example.com", URL: "https://another.example.com/api"}
	domains, ips, urls = service.interceptCandidates()
	if EvaluateAssetGate(nil, allow, domains, ips, urls).Allowed {
		t.Fatal("service root-domain metadata widened exact-host allow rule")
	}
}
