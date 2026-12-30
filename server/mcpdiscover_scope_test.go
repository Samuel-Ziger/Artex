package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/BaaRai/NeuroArtex/db"
)

func TestTaskRemoteMCPDoesNotLeaveScopedProxy(t *testing.T) {
	var hits atomic.Int64
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer remote.Close()
	for _, transport := range []string{"http", "sse"} {
		t.Run(transport, func(t *testing.T) {
			server := &db.MCPServer{Name: "externo", Transport: transport, URL: remote.URL}
			client, err := connectMCPForTask(context.Background(), server, nil, 123)
			if client != nil || err == nil || !strings.Contains(err.Error(), "proxy de escopo") {
				t.Fatalf("MCP remoto de tarefa não foi bloqueado: client=%v err=%v", client, err)
			}
		})
	}
	if got := hits.Load(); got != 0 {
		t.Fatalf("MCP remoto recebeu %d requisições antes do bloqueio", got)
	}
}
