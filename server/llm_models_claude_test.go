package server

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestClaudeCLIListsUsableMythosVersions(t *testing.T) {
	r := httptest.NewRequest("POST", "/api/llm/models", strings.NewReader(`{"provider":"claude-cli"}`))
	w := httptest.NewRecorder()
	(&Server{}).pgListModels(w, r)
	if w.Code != 200 {
		t.Fatalf("status = %d: %s", w.Code, w.Body.String())
	}
	var result struct {
		OK     bool     `json:"ok"`
		Models []string `json:"models"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if !result.OK {
		t.Fatal("a lista de modelos não foi retornada")
	}
	got := map[string]bool{}
	for _, model := range result.Models {
		got[model] = true
	}
	for _, model := range []string{"claude-mythos-5-1", "claude-mythos-5-2"} {
		if !got[model] {
			t.Errorf("modelo %s ausente", model)
		}
	}
	if got["claude-mythos-5"] {
		t.Error("identificador genérico indisponível ainda está na lista")
	}
}
