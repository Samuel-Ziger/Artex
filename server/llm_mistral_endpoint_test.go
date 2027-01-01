package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/BaaRai/NeuroArtex/agent"
)

func TestMistralEndpointGuardCoversProfileAndModelList(t *testing.T) {
	s := &Server{}
	cfg := agent.ConfigFrom("openai", "mistral-medium-3-5", "", "", "")
	if err := s.checkModelRoute(context.Background(), cfg); err == nil {
		t.Fatal("profile route accepted a Mistral model without a base URL")
	}

	// Cancel the request as an extra safety net: this handler must refuse before
	// any attempt to list models on the OpenAI default endpoint.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	body, _ := json.Marshal(map[string]any{
		"provider": "openai", "model": "mistral-medium-3-5",
		"base_url": "", "api_key": "synthetic-mistral-key",
	})
	req := httptest.NewRequest(http.MethodPost, "/api/llm/models", bytes.NewReader(body)).WithContext(ctx)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	s.pgListModels(rec, req)
	var got struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.OK || !strings.Contains(got.Error, "Mistral") {
		t.Fatalf("model list did not refuse the missing Mistral URL: %+v", got)
	}
}
