package scopenet

import (
	"context"
	"database/sql"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/BaaRai/NeuroArtex/db"
)

func TestInspectedURLBlocksKeepAllowedPathOnSameHost(t *testing.T) {
	rules := []db.AssetInterceptRule{
		{Enabled: true, Kind: "fuzzy_url", Pattern: "/support/"},
		{Enabled: true, Kind: "exact_url", Pattern: "https://APP.example/advuew/*"},
	}
	for _, test := range []struct {
		raw  string
		deny bool
	}{
		{"https://app.example/", false},
		{"https://app.example/products", false},
		{"https://app.example/supporter", false},
		{"https://app.example/support", true},
		{"https://app.example/a/support/article", true},
		{"https://app.example/advuew/item", true},
		{"https://other.example/advuew/item", false},
		{"https://app.example/%73upport/hidden", true},
		{"https://app.example/foo/../support/hidden", true},
		{"https://app.example//support/hidden", true},
		{"https://app.example/products?next=%2fsupport%2f", true},
	} {
		u, err := url.Parse(test.raw)
		if err != nil {
			t.Fatal(err)
		}
		if err := checkInspectedURLBlocks(rules, u); (err != nil) != test.deny {
			t.Errorf("%q: erro %v, queria bloqueio=%v", test.raw, err, test.deny)
		}
	}
	if err := checkInspectedURLBlocks([]db.AssetInterceptRule{{Enabled: true, Kind: "fuzzy_url", Pattern: "admin"}}, mustURL(t, "https://app.example/")); err == nil {
		t.Fatal("regra URL ambígua abriu o host")
	}
}

func TestInspectedWebFetchRechecksRedirectAndAppliesHeaders(t *testing.T) {
	var forbiddenHits, headerHits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Research") == "test" {
			headerHits.Add(1)
		}
		switch r.URL.Path {
		case "/redirect-blocked":
			http.Redirect(w, r, "/support/private", http.StatusFound)
		case "/redirect-allowed":
			http.Redirect(w, r, "/products", http.StatusFound)
		case "/support/private":
			forbiddenHits.Add(1)
			w.WriteHeader(http.StatusOK)
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer server.Close()
	rules := []db.AssetInterceptRule{{Enabled: true, Kind: "fuzzy_url", Pattern: "/support/"}}
	for _, useHeader := range []bool{false, true} {
		t.Run(map[bool]string{false: "sem_cabecalho", true: "com_cabecalho"}[useHeader], func(t *testing.T) {
			var headers []db.TaskRequiredHeader
			if useHeader {
				headers = []db.TaskRequiredHeader{{Name: "X-Research", Value: "test"}}
			}
			transport := &requiredHeaderTransport{headers: headers, authorize: func(_ context.Context, u *url.URL, tunnel bool) (net.IP, error) {
				if tunnel {
					t.Fatal("WebFetch tentou CONNECT")
				}
				if err := checkInspectedURLBlocks(rules, u); err != nil {
					return nil, err
				}
				return net.ParseIP("127.0.0.1"), nil
			}}
			client := &http.Client{Transport: transport}
			if resp, err := client.Get(server.URL + "/redirect-allowed"); err != nil {
				t.Fatal(err)
			} else {
				_ = resp.Body.Close()
			}
			if _, err := client.Get(server.URL + "/redirect-blocked"); err == nil || !strings.Contains(err.Error(), "caminho excluído") {
				t.Fatalf("redirect proibido não bloqueado: %v", err)
			}
			if _, err := client.Get(server.URL + "/%73upport/private"); err == nil {
				t.Fatal("caminho codificado não bloqueado")
			}
		})
	}
	if forbiddenHits.Load() != 0 {
		t.Fatalf("caminho excluído recebeu %d requisições", forbiddenHits.Load())
	}
	if headerHits.Load() != 3 { // redirect start and final + blocked redirect start
		t.Fatalf("cabeçalho obrigatório aplicado em %d requisições, queria 3", headerHits.Load())
	}
}

func TestInspectedIPCheckRejectsPrivateAndRunnerNever(t *testing.T) {
	u := mustURL(t, "https://approved.example/")
	ctx := context.Background()
	if err := inspectedIPCheck(ctx, 7, u, net.ParseIP("10.1.2.3"), nil); err == nil {
		t.Fatal("DNS de host aprovado apontou a IP privado")
	}
	if err := inspectedIPCheck(ctx, 7, u, net.ParseIP("1.1.1.1"), nil); err != nil {
		t.Fatalf("IP público aprovado foi bloqueado: %v", err)
	}
	if err := inspectedIPCheck(ctx, 7, u, net.ParseIP("1.1.1.1"), []netip.Prefix{netip.MustParsePrefix("1.1.1.0/24")}); err == nil {
		t.Fatal("NeverCIDRs do runner não bloqueou IP")
	}
}

func TestInspectedWebFetchFailsClosedWhenPolicyReadFails(t *testing.T) {
	sqlDB, err := sql.Open("pgx", "postgres://127.0.0.1:1/unreachable")
	if err != nil {
		t.Fatal(err)
	}
	_ = sqlDB.Close()
	tool := NewTaskWebFetch(&db.DB{DB: sqlDB}, 7)
	input, _ := json.Marshal(map[string]any{"url": "https://approved.example/products"})
	result, err := tool.Call(context.Background(), input, nil)
	if err != nil || !result.IsError || !strings.Contains(result.Flatten(), "política de cabeçalhos indisponível") {
		t.Fatalf("falha de leitura abriu WebFetch: result=%v, err=%v", result, err)
	}
}

func mustURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return u
}
