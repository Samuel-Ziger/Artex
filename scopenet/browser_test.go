package scopenet

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/BaaRai/NeuroArtex/db"
	"github.com/Autumn-27/norma/mcp"
)

// This opt-in integration test proves that Chromium itself, rather than only
// the MCP Node process, can reach an authorized target through the task proxy.
func TestBrowserMCPWithScopedProxy(t *testing.T) {
	if os.Getenv("ARTEX_TEST_DB_ISOLATED") != "1" || os.Getenv("ARTEX_TEST_PG_DSN") == "" {
		t.Skip("exige banco de teste isolado")
	}
	for _, binary := range []string{"bwrap", "socat", "npx", "chromium"} {
		if _, err := exec.LookPath(binary); err != nil {
			t.Skipf("%s indisponível", binary)
		}
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root := strings.TrimSuffix(wd, "/scopenet")
	var ip string
	addrs, _ := net.InterfaceAddrs()
	for _, addr := range addrs {
		if n, ok := addr.(*net.IPNet); ok && n.IP.To4() != nil && !n.IP.IsLoopback() {
			ip = n.IP.String()
			break
		}
	}
	if ip == "" {
		t.Skip("sem IP não-loopback")
	}
	ln, err := net.Listen("tcp", net.JoinHostPort(ip, "0"))
	if err != nil {
		t.Skipf("listener local indisponível: %v", err)
	}
	var hits atomic.Int64
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		_, _ = w.Write([]byte("navegação permitida pelo proxy da tarefa"))
	})}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })
	database, err := db.Open(os.Getenv("ARTEX_TEST_PG_DSN"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	scope, err := db.PrepareEngagementScope([]string{ip}, nil)
	if err != nil {
		t.Fatal(err)
	}
	task, err := database.CreateTaskWithOptions("Teste navegador", "Proxy", db.TaskCreateOptions{InterceptRules: scope.Rules})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = database.Exec(`DELETE FROM tasks WHERE id=$1`, task.ID)
		_, _ = database.Exec(`DELETE FROM explorations WHERE id=$1`, task.ExplorationID)
	})
	proxy, err := New(database, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer proxy.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	cmd, err := Command(ctx, proxy.SocketPath, root, nil, "./browser/run_mcp.sh", "--proxy-server", "http://127.0.0.1:8788", "--no-sandbox", "--isolated")
	if err != nil {
		t.Fatal(err)
	}
	env := map[string]string{}
	for _, pair := range cmd.Env {
		key, value, ok := strings.Cut(pair, "=")
		if ok {
			env[key] = value
		}
	}
	client, err := mcp.NewStdioClient(ctx, "browser", cmd.Path, env, cmd.Args[1:]...)
	if err != nil {
		probe, probeErr := Command(ctx, proxy.SocketPath, root, nil, "./browser/run_mcp.sh", "--proxy-server", "http://127.0.0.1:8788", "--no-sandbox", "--isolated")
		if probeErr == nil {
			probe.Stdin = strings.NewReader("{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"initialize\",\"params\":{\"protocolVersion\":\"2024-11-05\",\"capabilities\":{},\"clientInfo\":{\"name\":\"test\",\"version\":\"1\"}}\n")
			output, _ := probe.CombinedOutput()
			if len(output) > 3000 {
				output = output[:3000]
			}
			t.Fatalf("%v; saída de diagnóstico: %s", err, output)
		}
		t.Fatal(err)
	}
	defer client.Close()
	tools, err := client.Tools(ctx)
	if err != nil {
		t.Fatal(err)
	}
	target := fmt.Sprintf("http://%s:%d/", ip, ln.Addr().(*net.TCPAddr).Port)
	for _, tool := range tools {
		if tool.Name() != "mcp__browser__browser_navigate" {
			continue
		}
		input, _ := json.Marshal(map[string]string{"url": target})
		result, err := tool.Call(ctx, input, nil)
		if err != nil || result.IsError {
			t.Fatalf("navegação falhou: %v %s", err, result.Flatten())
		}
		if hits.Load() == 0 {
			t.Fatal("Chromium não acessou o alvo autorizado")
		}
		return
	}
	t.Fatal("browser_navigate indisponível no MCP")
}
