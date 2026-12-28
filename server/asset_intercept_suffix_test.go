package server

import "testing"

func TestDomainSuffixRuleRequiresValidDomain(t *testing.T) {
	for _, input := range []string{".", "com", "*.example.com", "https://example.com"} {
		req := assetInterceptRuleReq{Kind: "domain_suffix", Pattern: input}
		if err := validateAssetInterceptRuleReq(&req); err == nil {
			t.Errorf("accepted invalid suffix %q", input)
		}
	}
	req := assetInterceptRuleReq{Kind: "domain_suffix", Pattern: "Example.com"}
	if err := validateAssetInterceptRuleReq(&req); err != nil || req.Pattern != "example.com" {
		t.Fatalf("valid suffix rejected or not normalized: %q, %v", req.Pattern, err)
	}
}
