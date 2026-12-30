package server

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestOASTPublicBaseURLReadsFreshFileOnEveryCall(t *testing.T) {
	path := filepath.Join(t.TempDir(), "url")
	t.Setenv("ARTEX_OAST_BASE_URL_FILE", path)
	t.Setenv("ARTEX_OAST_BASE_URL", "https://fixo.example")
	for _, want := range []string{"https://primeiro.example", "https://segundo.example"} {
		if err := os.WriteFile(path, []byte(want+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := oastPublicBaseURL(); got != want {
			t.Fatalf("URL dinâmica = %q; esperada %q", got, want)
		}
	}
	old := time.Now().Add(-time.Minute)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	if got := oastPublicBaseURL(); got != "" {
		t.Fatalf("URL antiga aceita: %q", got)
	}
}

func TestOASTPublicBaseURLFixedFallback(t *testing.T) {
	t.Setenv("ARTEX_OAST_BASE_URL_FILE", "")
	t.Setenv("ARTEX_OAST_BASE_URL", "https://fixo.example")
	if got := oastPublicBaseURL(); got != "https://fixo.example" {
		t.Fatalf("URL fixa = %q", got)
	}
}
