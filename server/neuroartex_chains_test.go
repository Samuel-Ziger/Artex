package server

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestListChainsFromSkillLibrary(t *testing.T) {
	dir := t.TempDir()
	chainDir := filepath.Join(dir, "chain-demo")
	if err := os.MkdirAll(chainDir, 0700); err != nil {
		t.Fatal(err)
	}
	skill := "---\nname: chain-demo\ndescription: \"Demo chain\"\ncategory: chains\n---\n\n# Demo\n\n### Stage 1. Recon\nfoo\n### Stage 2. Exploit\nbar\n"
	if err := os.WriteFile(filepath.Join(chainDir, "SKILL.md"), []byte(skill), 0600); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(dir, "normal-skill")
	if err := os.MkdirAll(other, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(other, "SKILL.md"), []byte("---\nname: normal-skill\ndescription: \"Not a chain\"\ncategory: recon\n---\n"), 0600); err != nil {
		t.Fatal(err)
	}
	s := &Server{skillDir: dir}
	rec := httptest.NewRecorder()
	s.nxListChains(rec, httptest.NewRequest("GET", "/api/neuroartex/chains", nil))
	var out struct {
		Chains []struct {
			Name  string `json:"name"`
			Steps int    `json:"steps"`
		} `json:"chains"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Chains) != 1 || out.Chains[0].Name != "chain-demo" || out.Chains[0].Steps != 2 {
		t.Fatalf("unexpected chains: %+v", out.Chains)
	}
}
