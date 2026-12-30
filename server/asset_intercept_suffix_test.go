package server

import "testing"

func TestDomainSuffixRuleRequiresValidDomain(t *testing.T) {
	for _, input := range []string{".", "com", "https://example.com"} {
		req := assetInterceptRuleReq{Kind: "domain_suffix", Pattern: input}
		if err := validateAssetInterceptRuleReq(&req); err == nil {
			t.Errorf("accepted invalid suffix %q", input)
		}
	}
	// A "*." (or leading-dot) prefix is a valid suffix spelling: the validator
	// normalizes it to the bare domain, which is apex-inclusive (the Neuro
	// intercept layer), rather than treating it as malformed input.
	for _, c := range []struct{ in, want string }{
		{"Example.com", "example.com"},
		{"*.example.com", "example.com"},
		{".example.com", "example.com"},
	} {
		req := assetInterceptRuleReq{Kind: "domain_suffix", Pattern: c.in}
		if err := validateAssetInterceptRuleReq(&req); err != nil || req.Pattern != c.want {
			t.Fatalf("valid suffix %q rejected or not normalized: %q, %v", c.in, req.Pattern, err)
		}
	}
}
