package server

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/BaaRai/NeuroArtex/db"
	actool "github.com/Autumn-27/norma/tool"
)

func TestTaskScopedHexStrikeMCP(t *testing.T) {
	if os.Getenv("ARTEX_TEST_DB_ISOLATED") != "1" || os.Getenv("ARTEX_TEST_PG_DSN") == "" {
		t.Skip("exige banco de teste isolado")
	}
	for _, binary := range []string{"bwrap", "socat", "curl"} {
		if _, err := exec.LookPath(binary); err != nil {
			t.Skipf("%s indisponível", binary)
		}
	}
	database, err := db.Open(os.Getenv("ARTEX_TEST_PG_DSN"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	scope, err := db.PrepareEngagementScope([]string{"192.0.2.80"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	task, err := database.CreateTaskWithOptions("HexStrike isolado", "teste de saúde MCP", db.TaskCreateOptions{InterceptRules: scope.Rules})
	if err != nil {
		t.Fatal(err)
	}
	defer database.DeleteTask(task.ID)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	client, err := connectMCPForTask(ctx, &db.MCPServer{Name: "hexstrike", Transport: "stdio", Command: "./hexstrike/run_mcp.sh", Args: json.RawMessage(`[]`)}, database, task.ID)
	if err != nil {
		t.Fatalf("HexStrike no namespace: %v", err)
	}
	defer client.Close()
	tools, err := client.Tools(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var health, httpTest actool.CoreTool
	for _, tool := range tools {
		switch {
		case strings.HasSuffix(tool.Name(), "server_health"):
			health = tool
		case strings.HasSuffix(tool.Name(), "http_framework_test"):
			httpTest = tool
		}
	}
	if health == nil || httpTest == nil {
		t.Fatalf("ferramentas HexStrike não descobertas: saúde=%t HTTP=%t", health != nil, httpTest != nil)
	}
	result, err := health.Call(ctx, json.RawMessage(`{}`), nil)
	if err != nil || result.IsError || !strings.Contains(strings.ToLower(result.Flatten()), "healthy") {
		t.Fatalf("saúde do HexStrike no namespace: erro=%v resposta=%q", err, result.Flatten())
	}
	result, err = httpTest.Call(ctx, json.RawMessage(`{"url":"http://203.0.113.42/"}`), nil)
	if err != nil {
		t.Fatalf("teste HTTP fora do escopo: %v", err)
	}
	if !strings.Contains(result.Flatten(), "403") && !strings.Contains(strings.ToLower(result.Flatten()), "fora do escopo") {
		t.Fatalf("destino fora do escopo não recebeu bloqueio verificável: %q", result.Flatten())
	}
}
