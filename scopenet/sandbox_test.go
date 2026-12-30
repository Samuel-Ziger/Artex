package scopenet

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/BaaRai/NeuroArtex/db"
)

func TestSandboxProxyScope(t *testing.T) {
	if os.Getenv("ARTEX_TEST_DB_ISOLATED") != "1" || os.Getenv("ARTEX_TEST_PG_DSN") == "" {
		t.Skip("exige banco de teste isolado")
	}
	for _, binary := range []string{"bwrap", "socat", "curl"} {
		if _, err := exec.LookPath(binary); err != nil {
			t.Skipf("%s indisponível", binary)
		}
	}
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
		t.Skipf("listener indisponível: %v", err)
	}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("permitido")) })}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })
	d, err := db.Open(os.Getenv("ARTEX_TEST_PG_DSN"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	scope, err := db.PrepareEngagementScope([]string{ip}, nil)
	if err != nil {
		t.Fatal(err)
	}
	task, err := d.CreateTaskWithOptions("teste", "rede", db.TaskCreateOptions{InterceptRules: scope.Rules})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = d.Exec(`DELETE FROM tasks WHERE id=$1`, task.ID)
		_, _ = d.Exec(`DELETE FROM explorations WHERE id=$1`, task.ExplorationID)
	})
	p, err := New(d, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	wd, _ := os.Getwd()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	url := fmt.Sprintf("http://%s:%d/", ip, ln.Addr().(*net.TCPAddr).Port)
	run := func(script string) (string, error) {
		cmd, err := Command(ctx, p.SocketPath, wd, nil, "/bin/bash", "-c", script)
		if err != nil {
			return "", err
		}
		out, err := cmd.CombinedOutput()
		return strings.TrimSpace(string(out)), err
	}
	if out, err := run("curl -q -sS --max-time 3 " + url); err != nil || out != "permitido" {
		t.Fatalf("permitido: %q %v", out, err)
	}
	tlsListener, err := net.Listen("tcp", net.JoinHostPort(ip, "0"))
	if err != nil {
		t.Fatal(err)
	}
	tlsServer := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("tls permitido"))
	}))
	tlsServer.Listener = tlsListener
	tlsServer.StartTLS()
	t.Cleanup(tlsServer.Close)
	tlsURL := fmt.Sprintf("https://%s:%d/", ip, tlsListener.Addr().(*net.TCPAddr).Port)
	if out, err := run("curl -q -ksS --max-time 3 " + tlsURL); err != nil || out != "tls permitido" {
		t.Fatalf("HTTPS autorizado via CONNECT: %q %v", out, err)
	}
	if out, err := run("curl -q -sS --max-time 3 -o /dev/null -w '%{http_code}' http://203.0.113.42/"); err != nil || out != "403" {
		t.Fatalf("fora do escopo: %q %v", out, err)
	}
	if out, err := run("curl -q -sS --max-time 2 --noproxy '*' " + url); err == nil {
		t.Fatalf("rede direta escapou: %q", out)
	}
}
