package mcphttp

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
)

func TestNoRedirectClientPinsHandshakeAndToolCalls(t *testing.T) {
	t.Run("handshake", func(t *testing.T) {
		var redirected atomic.Int32
		srv := newLocalMCPServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/other" {
				redirected.Add(1)
				return
			}
			http.Redirect(w, r, "/other", http.StatusTemporaryRedirect)
		}))
		_, err := NewNoRedirect(t.Context(), "rag-interno", srv.URL+"/mcp", nil, false, 1)
		if err == nil || !strings.Contains(err.Error(), "refusing redirect") || redirected.Load() != 0 {
			t.Fatalf("redirecionamento no handshake: erro=%v destino=%d", err, redirected.Load())
		}
	})

	t.Run("tool call", func(t *testing.T) {
		var redirected atomic.Int32
		srv := newLocalMCPServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/other" {
				redirected.Add(1)
				return
			}
			if r.URL.Path != "/mcp" {
				http.NotFound(w, r)
				return
			}
			var req rpcRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			switch req.Method {
			case "initialize":
				fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%d,"result":{"protocolVersion":"2025-06-18","capabilities":{},"serverInfo":{"name":"rag","version":"1"}}}`, req.ID)
			case "notifications/initialized":
				w.WriteHeader(http.StatusAccepted)
			case "tools/list":
				fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%d,"result":{"tools":[{"name":"consultar_rag","inputSchema":{"type":"object"}}]}}`, req.ID)
			case "tools/call":
				http.Redirect(w, r, "/other", http.StatusTemporaryRedirect)
			default:
				http.NotFound(w, r)
			}
		}))
		client, err := NewNoRedirect(t.Context(), "rag-interno", srv.URL+"/mcp", nil, false, 1)
		if err != nil {
			t.Fatal(err)
		}
		defer client.Close()
		tools, err := client.Tools(t.Context())
		if err != nil || len(tools) != 1 {
			t.Fatalf("ferramentas=%v erro=%v", tools, err)
		}
		result, err := tools[0].Call(t.Context(), json.RawMessage(`{}`), nil)
		if err != nil || !result.IsError || redirected.Load() != 0 {
			t.Fatalf("chamada seguiu redirecionamento: erro=%v resultado=%+v destino=%d", err, result, redirected.Load())
		}
	})
}
