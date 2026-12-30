package server

import "testing"

func TestNormalizeArchivedRoute(t *testing.T) {
	got, family := normalizeArchivedRoute("/api/v1/convites/12345?cache=1")
	if got != "/api/v1/convites/{id}" || family != "/api/v*/convites/{id}" {
		t.Fatalf("rota=%q família=%q", got, family)
	}
	routes := extractedAPIRoutes([]byte(`fetch('/api/v2/convites/aceitar'); const x="/graphql"`))
	if routes["/api/v2/convites/aceitar"] == "" || routes["/graphql"] == "" {
		t.Fatalf("rotas extraídas: %#v", routes)
	}
	params := extractedAPIParameters([]byte(`fetch('/api/v2/convites/aceitar?token=x&locale=pt')`))
	if got := params["/api/v2/convites/aceitar"]; len(got) != 2 || got[0] != "locale" || got[1] != "token" {
		t.Fatalf("parâmetros: %#v", got)
	}
	if got := representativeCaptures([][]string{{"old"}, {"new"}}, 1); len(got) != 1 || got[0][0] != "new" {
		t.Fatalf("captura única: %#v", got)
	}
}
