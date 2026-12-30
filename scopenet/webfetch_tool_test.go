package scopenet

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/BaaRai/NeuroArtex/db"
)

func TestTaskWebFetchKeepsRedirectsInScope(t *testing.T) {
	if os.Getenv("ARTEX_TEST_DB_ISOLATED") != "1" || os.Getenv("ARTEX_TEST_PG_DSN") == "" {
		t.Skip("exige banco de teste isolado")
	}
	var host string
	interfaces, _ := net.InterfaceAddrs()
	for _, address := range interfaces {
		if network, ok := address.(*net.IPNet); ok && network.IP.To4() != nil && !network.IP.IsLoopback() {
			host = network.IP.String()
			break
		}
	}
	if host == "" {
		t.Skip("sem IP não-loopback")
	}
	listener, err := net.Listen("tcp", net.JoinHostPort(host, "0"))
	if err != nil {
		t.Skipf("listener indisponível: %v", err)
	}
	var staticHits atomic.Int32
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/redirect":
			http.Redirect(w, r, "http://203.0.113.42/fora", http.StatusFound)
		case "/static.js":
			staticHits.Add(1)
			_, _ = w.Write([]byte("deveria ser bloqueado"))
		default:
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte("<html><body>MARCADOR-ESCOPADO</body></html>"))
		}
	})}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	database, err := db.Open(os.Getenv("ARTEX_TEST_PG_DSN"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	scope, err := db.PrepareEngagementScope([]string{host}, nil)
	if err != nil {
		t.Fatal(err)
	}
	task, err := database.CreateTaskWithOptions("WebFetch isolado", "rede HTTP", db.TaskCreateOptions{InterceptRules: scope.Rules})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = database.Exec(`DELETE FROM tasks WHERE id=$1`, task.ID)
		_, _ = database.Exec(`DELETE FROM explorations WHERE id=$1`, task.ExplorationID)
	})
	tool := NewTaskWebFetch(database, task.ID)
	base := fmt.Sprintf("http://%s:%d", host, listener.Addr().(*net.TCPAddr).Port)
	call := func(path string) string {
		t.Helper()
		input, _ := json.Marshal(map[string]any{"url": base + path, "extract": true})
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		result, err := tool.Call(ctx, input, nil)
		if err != nil {
			t.Fatal(err)
		}
		return result.Flatten()
	}
	if got := call("/page"); !strings.Contains(got, "MARCADOR-ESCOPADO") || !strings.Contains(got, base+"/page") {
		t.Fatalf("página autorizada não foi formatada: %q", got)
	}
	if got := call("/redirect"); !strings.Contains(got, "ARTEX bloqueou a URL fora do escopo") || strings.Contains(got, "MARCADOR-ESCOPADO") {
		t.Fatalf("redirecionamento fora do escopo não foi bloqueado: %q", got)
	}
	if got := call("/static.js"); !strings.Contains(got, "não busca arquivos estáticos") || staticHits.Load() != 0 {
		t.Fatalf("recurso estático acessado indevidamente: %q (pedidos=%d)", got, staticHits.Load())
	}
}
