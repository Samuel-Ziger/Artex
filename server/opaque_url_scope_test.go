package server

import (
	"testing"

	"github.com/BaaRai/NeuroArtex/db"
)

func TestOpaqueURLRestrictionForRules(t *testing.T) {
	allow := []db.AssetInterceptRule{{Enabled: true, Action: "allow", Kind: "exact_domain", Pattern: "app.example.com"}}
	urlBlock := db.AssetInterceptRule{Enabled: true, Action: "block", Kind: "exact_url", Pattern: "https://app.example.com/private"}
	for _, tc := range []struct {
		name           string
		global, blocks []db.AssetInterceptRule
		allows         []db.AssetInterceptRule
		want           bool
	}{
		{"sem URL bloqueada", nil, []db.AssetInterceptRule{{Enabled: true, Kind: "exact_domain", Pattern: "other.example.com"}}, allow, false},
		{"exclusão URL da tarefa", nil, []db.AssetInterceptRule{urlBlock}, allow, true},
		{"URL global no host permitido", []db.AssetInterceptRule{urlBlock}, nil, allow, true},
		{"URL global fora do host permitido", []db.AssetInterceptRule{{Enabled: true, Kind: "exact_url", Pattern: "https://other.example.com/private"}}, nil, allow, false},
		{"fuzzy URL global pode atingir qualquer host", []db.AssetInterceptRule{{Enabled: true, Kind: "fuzzy_url", Pattern: "/private"}}, nil, allow, true},
		{"URL desativada", nil, []db.AssetInterceptRule{{Enabled: false, Kind: "exact_url", Pattern: "https://app.example.com/private"}}, allow, false},
		{"permissão URL legada", nil, nil, []db.AssetInterceptRule{{Enabled: true, Action: "allow", Kind: "exact_url", Pattern: "https://app.example.com/public"}}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := opaqueURLRestrictionForRules(tc.global, tc.blocks, tc.allows); got != tc.want {
				t.Fatalf("opaqueURLRestrictionForRules = %t, esperado %t", got, tc.want)
			}
		})
	}
}
