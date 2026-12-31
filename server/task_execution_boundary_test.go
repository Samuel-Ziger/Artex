package server

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	actool "github.com/Autumn-27/norma/tool"
	"github.com/BaaRai/NeuroArtex/agent"
	"github.com/BaaRai/NeuroArtex/db"
)

func TestRequiredSandboxKeepsRunnerBash(t *testing.T) {
	withSandboxRequired(t)
	// In production the original Bash is already a sandboxBashTool. The
	// network wrapper must preserve it, rather than replace Call with a host
	// bwrap process. A non-nil DB makes the old wrapper path applicable.
	bash := actool.NewBash()
	if got := wrapTaskBashForNetwork(bash, &db.DB{}, 123); got != bash {
		t.Fatal("required sandbox Bash was replaced by the host launcher")
	}
}

func TestTaskMCPDispatchUsesRunnerAndRefusesRemote(t *testing.T) {
	withSandboxRequired(t)
	ctx := agent.WithRunInfo(context.Background(), agent.RunInfo{TaskID: 123})
	args, _ := json.Marshal([]string{"-c", "exit 0"})
	stdio := &db.MCPServer{Name: "task-test", Transport: "stdio", Command: "sh", Args: args}
	client, err := connectMCPForRun(ctx, stdio, nil, ExecPrivilege{})
	if client != nil || err == nil || !strings.Contains(err.Error(), "task-scoped stdio MCP requires task context") {
		t.Fatalf("task stdio MCP did not select the runner: client=%v err=%v", client, err)
	}
	for _, transport := range []string{"http", "sse"} {
		remote := &db.MCPServer{Name: "remote-test", Transport: transport, URL: "http://127.0.0.1:1"}
		client, err := connectMCPForRun(ctx, remote, nil, ExecPrivilege{})
		if client != nil || err == nil || !strings.Contains(err.Error(), "proxy de escopo") {
			t.Fatalf("task %s MCP escaped task routing: client=%v err=%v", transport, client, err)
		}
		// The sandbox identity is also a task identity when the optional RunInfo
		// is absent. It must not fall through to the platform MCP connector.
		sandboxCtx := agent.WithSandboxRunInfo(context.Background(), agent.SandboxRunInfo{TaskID: "123"})
		client, err = connectMCPForRun(sandboxCtx, remote, nil, ExecPrivilege{})
		if client != nil || err == nil || !strings.Contains(err.Error(), "proxy de escopo") {
			t.Fatalf("sandbox %s MCP escaped task routing: client=%v err=%v", transport, client, err)
		}
	}
}
