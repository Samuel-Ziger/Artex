package server

import "testing"

func TestResolveBugBountyHeaders(t *testing.T) {
	if !isBugBountyCategoryName("Bug Bounty") || isBugBountyCategoryName("Pentest") {
		t.Fatal("categoria de Bug Bounty não reconhecida corretamente")
	}
	templates := map[string]string{"X-Correlation-Id": "bc-{username}"}
	got, err := resolveBugBountyHeaders("default", "", "ziger", true, templates)
	if err != nil || got["X-Correlation-Id"] != "bc-ziger" {
		t.Fatalf("cabeçalho padrão: %v, %v", got, err)
	}
	got, err = resolveBugBountyHeaders("custom", "outro", "ziger", true, templates)
	if err != nil || got["X-Correlation-Id"] != "bc-outro" {
		t.Fatalf("cabeçalho personalizado: %v, %v", got, err)
	}
	for _, tc := range []struct {
		name, mode, custom string
		bugBounty          bool
		headers            map[string]string
	}{
		{"fora da categoria", "default", "", false, templates},
		{"sem cabeçalho", "default", "", true, nil},
		{"sem placeholder", "default", "", true, map[string]string{"X-Test": "literal"}},
		{"username inválido", "custom", "com espaço", true, templates},
		{"desativado com placeholder", "none", "", true, templates},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := resolveBugBountyHeaders(tc.mode, tc.custom, "ziger", tc.bugBounty, tc.headers); err == nil {
				t.Fatal("esperava rejeição")
			}
		})
	}
	got, err = resolveBugBountyHeaders("none", "", "ziger", true, nil)
	if err != nil || len(got) != 0 {
		t.Fatalf("modo desativado: %v, %v", got, err)
	}
	got, err = resolveBugBountyHeaders("none", "", "ziger", true, map[string]string{"X-Request-Purpose": "Research"})
	if err != nil || got["X-Request-Purpose"] != "Research" {
		t.Fatalf("cabeçalho literal: %v, %v", got, err)
	}
}
