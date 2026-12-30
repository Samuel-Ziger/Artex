package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/Autumn-27/norma/llm"
	"github.com/BaaRai/NeuroArtex/db"
)

// writeAnthropicStreamText emits a minimal Anthropic SSE turn. compress streams,
// so these mock servers must reply with event-stream chunks (as the real
// provider expects), not a single non-streaming JSON body. A non-empty
// stopReason is sent via message_delta (e.g. "max_tokens" to exercise the
// truncation guard); "end_turn"/"" leaves it unset.
func writeAnthropicStreamText(w http.ResponseWriter, text, stopReason string) {
	w.Header().Set("Content-Type", "text/event-stream")
	textJSON, _ := json.Marshal(text)
	fmt.Fprint(w, "event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"usage\":{\"input_tokens\":10,\"output_tokens\":0}}}\n\n")
	fmt.Fprint(w, "event: content_block_start\ndata: {\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"text\",\"text\":\"\"}}\n\n")
	fmt.Fprintf(w, "event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":%s}}\n\n", textJSON)
	if stopReason != "" && stopReason != "end_turn" {
		stopJSON, _ := json.Marshal(stopReason)
		fmt.Fprintf(w, "event: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":%s},\"usage\":{\"output_tokens\":6}}\n\n", stopJSON)
	}
	fmt.Fprint(w, "event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n")
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}
}

func sampleCompactionInputs() (*coldGraph, block, map[int64]*db.Node) {
	n1 := &db.Node{ID: 10, Kind: db.KindIntent, State: "done", Payload: json.RawMessage(`{"summary":"Scan /api/login"}`)}
	n2 := &db.Node{ID: 11, Kind: db.KindFact, State: "confirmed", Payload: json.RawMessage(`{"summary":"Login returns 401"}`)}
	g := newColdGraph(
		[]cgNode{
			{ID: 10, Kind: db.KindIntent, State: "done"},
			{ID: 11, Kind: db.KindFact, State: "confirmed"},
		},
		[]cgEdge{
			{From: 10, Rel: db.RelYields, To: 11},
		},
	)
	b := block{Members: []int64{10, 11}}
	return g, b, map[int64]*db.Node{10: n1, 11: n2}
}

// Regression for #550: compaction must not hardcode thinking={"type":"disabled"},
// which Claude Sonnet 5.5 rejects with HTTP 400 invalid_request_error.
func TestCompactorCompressDoesNotSendThinkingDisabled(t *testing.T) {
	var (
		mu     sync.Mutex
		bodies []map[string]any
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var m map[string]any
		_ = json.Unmarshal(raw, &m)
		mu.Lock()
		bodies = append(bodies, m)
		mu.Unlock()
		if th, ok := m["thinking"].(map[string]any); ok && th["type"] == "disabled" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"type":"error","error":{"type":"invalid_request_error","message":"To turn thinking off on this model, send \"thinking\": {\"type\": \"between_tools\"} instead of {\"type\": \"disabled\"}. The model does not think before responding."}}`))
			return
		}
		writeAnthropicStreamText(w, "Consolidated summary (#10,#11).", "end_turn")
	}))
	defer srv.Close()

	prov, err := llm.NewProvider(llm.Config{
		Format:  llm.FormatAnthropic,
		BaseURL: srv.URL,
		APIKey:  "test-key",
		Model:   "claude-sonnet-5-5",
	})
	if err != nil {
		t.Fatal(err)
	}

	c := NewCompactor(prov, "claude-sonnet-5-5")
	g, b, nodes := sampleCompactionInputs()
	got, err := c.compress(context.Background(), g, b, nodes)
	if err != nil {
		t.Fatalf("compress failed: %v", err)
	}
	if got != "Consolidated summary (#10,#11)." {
		t.Fatalf("unexpected compressed body: %q", got)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(bodies) != 1 {
		t.Fatalf("expected 1 request, got %d", len(bodies))
	}
	if _, hasThinking := bodies[0]["thinking"]; hasThinking {
		t.Fatalf("compaction request must not send rejected thinking parameter when profile has none: %+v", bodies[0]["thinking"])
	}
}

// Regression for #550: if a profile itself sets ThinkingType="disabled" and the
// provider returns the Anthropic 400 requesting thinking.type="between_tools",
// compaction retries once with "between_tools" and succeeds.
func TestCompactorCompressRetriesWithBetweenToolsOnAnthropic400(t *testing.T) {
	var (
		mu            sync.Mutex
		thinkingTypes []string
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var m map[string]any
		_ = json.Unmarshal(raw, &m)
		tt := ""
		if th, ok := m["thinking"].(map[string]any); ok {
			tt, _ = th["type"].(string)
		}
		mu.Lock()
		thinkingTypes = append(thinkingTypes, tt)
		mu.Unlock()
		if tt == "disabled" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"type":"error","error":{"type":"invalid_request_error","message":"To turn thinking off on this model, send \"thinking\": {\"type\": \"between_tools\"} instead of {\"type\": \"disabled\"}."}}`))
			return
		}
		if tt != "between_tools" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"type":"error","error":{"type":"invalid_request_error","message":"unexpected thinking mode"}}`))
			return
		}
		writeAnthropicStreamText(w, "Summary via between_tools (#10,#11).", "end_turn")
	}))
	defer srv.Close()

	prov, err := llm.NewProvider(llm.Config{
		Format:       llm.FormatAnthropic,
		BaseURL:      srv.URL,
		APIKey:       "test-key",
		Model:        "claude-sonnet-5-5",
		ThinkingType: "disabled",
	})
	if err != nil {
		t.Fatal(err)
	}

	c := NewCompactor(prov, "claude-sonnet-5-5")
	g, b, nodes := sampleCompactionInputs()
	got, err := c.compress(context.Background(), g, b, nodes)
	if err != nil {
		t.Fatalf("compress failed on between_tools fallback: %v", err)
	}
	if got != "Summary via between_tools (#10,#11)." {
		t.Fatalf("unexpected compressed body: %q", got)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(thinkingTypes) != 2 || thinkingTypes[0] != "disabled" || thinkingTypes[1] != "between_tools" {
		t.Fatalf("expected thinking sequence [disabled between_tools], got %v", thinkingTypes)
	}
}

func TestCompactorCompressRejectsTruncatedStopReason(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeAnthropicStreamText(w, "Partial digest cut off mid-", "max_tokens")
	}))
	defer srv.Close()

	prov, err := llm.NewProvider(llm.Config{
		Format:  llm.FormatAnthropic,
		BaseURL: srv.URL,
		APIKey:  "test-key",
		Model:   "claude-opus-4-8",
	})
	if err != nil {
		t.Fatal(err)
	}

	c := NewCompactor(prov, "claude-opus-4-8")
	g, b, nodes := sampleCompactionInputs()
	if _, err := c.compress(context.Background(), g, b, nodes); err == nil {
		t.Fatal("expected error when compaction reply stops with max_tokens, got nil")
	}
}
