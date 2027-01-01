package server

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Autumn-27/norma/mcp"
	actool "github.com/Autumn-27/norma/tool"
	"github.com/BaaRai/NeuroArtex/agent"
	"github.com/BaaRai/NeuroArtex/db"
	"github.com/BaaRai/NeuroArtex/mcphttp"
	"github.com/BaaRai/NeuroArtex/scopenet"
)

// mcpClient is the shared surface of a connected MCP server (stdio, Streamable HTTP,
// or legacy SSE),
// so tools/list and cleanup are handled uniformly regardless of transport.
type mcpClient interface {
	Tools(context.Context) ([]actool.CoreTool, error)
	Close() error
}

// connectMCP dials one MCP server per its transport. Callers must Close the client.
func connectMCP(ctx context.Context, m *db.MCPServer, priv ExecPrivilege) (mcpClient, error) {
	if sandboxBlocksStdioMCP(m) {
		return connectTaskMCP(ctx, m)
	}
	switch m.Transport {
	case "stdio":
		return connectLocalStdioMCP(ctx, m, priv)
	case "http":
		if m.URL == "" {
			return nil, fmt.Errorf("http transport is missing a URL")
		}
		// env map doubles as HTTP headers (e.g. Authorization).
		return mcphttp.New(ctx, m.Name, m.URL, jsonStrMap(m.Env), m.Insecure, m.TimeoutSeconds)
	case "sse":
		if m.URL == "" {
			return nil, fmt.Errorf("sse transport is missing a URL")
		}
		return mcphttp.NewSSE(ctx, m.Name, m.URL, jsonStrMap(m.Env), m.Insecure)
	default:
		return nil, fmt.Errorf("unknown transport %q", m.Transport)
	}
}

// Every task MCP follows the task's execution boundary, including connections
// opened later by a skill. A non-task connection retains the platform path.
func connectMCPForRun(ctx context.Context, m *db.MCPServer, database *db.DB, priv ExecPrivilege) (mcpClient, error) {
	if taskID := agent.RunInfoFrom(ctx).TaskID; taskID > 0 {
		return connectMCPForTask(ctx, m, database, taskID, priv)
	}
	if info, ok := agent.SandboxRunInfoFromContext(ctx); ok {
		taskID, err := strconv.ParseInt(info.TaskID, 10, 64)
		if err != nil || taskID <= 0 {
			return nil, errors.New("identificador da tarefa inválido para MCP em sandbox")
		}
		return connectMCPForTask(ctx, m, database, taskID, priv)
	}
	return connectMCP(ctx, m, priv)
}

// sandboxBlocksStdioMCP reports whether this stdio MCP must not run on the
// panel. In ARTEX_SANDBOX=required the panel never starts agent-controlled
// local processes: task stdio calls go to the runner; global discovery has no
// task workspace and stays refused. HTTP and SSE are platform-owned transports and
// keep their existing checks.
func sandboxBlocksStdioMCP(m *db.MCPServer) bool {
	return agent.SandboxRequired() && (m.Transport == "" || m.Transport == "stdio")
}

// connectPreparedSharedBrowserMCP is the sole exception to the required-mode
// panel stdio ban. It accepts only the seeded Playwright MCP after its arguments
// have been rewritten to an authenticated loopback CDP endpoint by
// prepareSharedBrowserMCP. Browser calls are still wrapped by sharedBrowserTool,
// which applies task-scope checks and the shared-browser operator gate.
func connectPreparedSharedBrowserMCP(ctx context.Context, m *db.MCPServer, priv ExecPrivilege) (mcpClient, error) {
	if !isPreparedSharedBrowserMCP(m) {
		return nil, fmt.Errorf("refusing to start a panel shared-browser MCP without its authenticated loopback CDP endpoint")
	}
	return connectLocalStdioMCP(ctx, m, priv)
}

// connectLocalStdioMCP starts an explicitly selected stdio MCP under the
// configured executor identity. Ordinary calls reach this only outside
// required sandbox mode; the prepared shared-browser path is separately
// allowlisted above.
func connectLocalStdioMCP(ctx context.Context, m *db.MCPServer, priv ExecPrivilege) (mcpClient, error) {
	if m == nil || m.Command == "" {
		return nil, fmt.Errorf("stdio transport is missing a command")
	}
	command, args, err := execDropCommand(priv, m.Command, jsonStrSlice(m.Args))
	if err != nil {
		return nil, err
	}
	return mcp.NewStdioClient(ctx, m.Name, command, withExecKeep(priv, jsonStrMap(m.Env)), args...)
}

// connectMCPForTask sends stdio to the task runner in required sandbox mode.
// With sandbox=off, local stdio MCP subprocesses use the task network namespace;
// HexStrike starts its backend and MCP adapter there. Other listed service
// bridges still need their host-side backend or the Codex service.
func connectMCPForTask(ctx context.Context, m *db.MCPServer, database *db.DB, taskID int64, privileges ...ExecPrivilege) (mcpClient, error) {
	if m == nil {
		return nil, errors.New("servidor MCP inexistente")
	}
	if taskID > 0 && !isLocalReadOnlyRAG(m) {
		urlRestricted, urlErr := taskHasOpaqueURLRestriction(database, taskID)
		if urlErr != nil {
			return nil, fmt.Errorf("política de URL da tarefa indisponível: %w", urlErr)
		}
		if urlRestricted {
			return nil, errors.New("MCP indisponível: exclusões por caminho não podem ser garantidas no tráfego opaco")
		}
		headers, err := database.TaskRequiredHeaders(taskID)
		if err != nil {
			return nil, fmt.Errorf("política de cabeçalhos da tarefa indisponível: %w", err)
		}
		if len(headers) > 0 {
			return nil, errors.New("MCP indisponível: cabeçalhos HTTP obrigatórios não podem ser garantidos no tráfego do servidor MCP")
		}
	}
	priv := ExecPrivilege{}
	if len(privileges) > 0 {
		priv = privileges[0]
	}
	if mcpTaskRemoteBlocked(m, taskID) {
		return nil, errors.New("MCP HTTP/SSE remoto indisponível em tarefas com proxy de escopo: o serviço remoto não passa pela rede isolada da tarefa")
	}
	if taskID > 0 && isLocalReadOnlyRAG(m) {
		// The Compose RAG never receives target requests. Refuse every redirect,
		// including same-origin changes of path, so this exception stays pinned
		// to the one configured read-only MCP endpoint.
		return mcphttp.NewNoRedirect(ctx, m.Name, m.URL, nil, false, m.TimeoutSeconds)
	}
	if agent.SandboxRequired() {
		// Required mode's stdio MCP client runs inside the task runner. Do not
		// replace it with scopenet.Command, which starts a process on the panel.
		return connectMCP(ctx, m, priv)
	}
	if taskID <= 0 || m.Transport != "stdio" || needsHostServiceNetwork(m.Name) {
		return connectMCP(ctx, m, priv)
	}
	if m.Command == "" {
		return nil, errors.New("transporte stdio não tem comando")
	}
	proxy, err := scopenet.New(database, taskID)
	if err != nil {
		return nil, err
	}
	workDir, err := os.Getwd()
	if err != nil {
		_ = proxy.Close()
		return nil, err
	}
	program, args := m.Command, jsonStrSlice(m.Args)
	if strings.EqualFold(m.Name, "hexstrike") {
		if _, err := os.Stat(filepath.Join(workDir, "hexstrike", "run_scoped_mcp.sh")); err != nil {
			if parent := filepath.Dir(workDir); parent != workDir {
				if _, parentErr := os.Stat(filepath.Join(parent, "hexstrike", "run_scoped_mcp.sh")); parentErr == nil {
					workDir = parent
				}
			}
		}
		program = filepath.Join(workDir, "hexstrike", "run_scoped_mcp.sh")
		args = nil
	} else if strings.EqualFold(m.Name, "browser") {
		args = append(args, "--proxy-server", "http://127.0.0.1:8788", "--no-sandbox", "--isolated")
	}
	cmd, err := scopenet.Command(ctx, proxy.SocketPath, workDir, nil, program, args...)
	if err != nil {
		_ = proxy.Close()
		return nil, err
	}
	env := jsonStrMap(m.Env)
	if env == nil {
		env = map[string]string{}
	}
	for _, pair := range cmd.Env {
		key, value, ok := strings.Cut(pair, "=")
		if !ok {
			continue
		}
		switch key {
		case "HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "NO_PROXY", "http_proxy", "https_proxy", "all_proxy", "no_proxy", "NODE_USE_ENV_PROXY":
			env[key] = value
		}
	}
	client, err := mcp.NewStdioClient(ctx, m.Name, cmd.Path, env, cmd.Args[1:]...)
	if err != nil {
		_ = proxy.Close()
		return nil, err
	}
	return &taskScopedMCPClient{mcpClient: client, proxy: proxy}, nil
}

func needsHostServiceNetwork(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "codex-mind", "codex-sol-daybreak":
		return true
	}
	return false
}

type taskScopedMCPClient struct {
	mcpClient
	proxy *scopenet.Proxy
}

func (c *taskScopedMCPClient) Close() error {
	err := c.mcpClient.Close()
	_ = c.proxy.Close()
	return err
}

// discoverAndCacheMCP connects to one MCP, lists its tools, and persists the tool
// names to mcp_tools_cache so the UI shows them without a live connection.
func (s *Server) discoverAndCacheMCP(ctx context.Context, m *db.MCPServer) error {
	if sandboxBlocksStdioMCP(m) {
		return fmt.Errorf("stdio MCP servers are not started on the panel while ARTEX_SANDBOX=required; configure an administrator MCP runtime profile on the runner; discovery takes place in a task")
	}
	cl, err := connectMCP(ctx, m, s.execPriv)
	if err != nil {
		_ = s.m.pg.UpdateMCPHealth(m.ID, false, err.Error())
		return err
	}
	defer cl.Close()
	ts, err := cl.Tools(ctx)
	if err != nil {
		_ = s.m.pg.UpdateMCPHealth(m.ID, false, err.Error())
		return err
	}
	_ = s.m.pg.UpdateMCPHealth(m.ID, true, "")
	tools := make([]db.MCPTool, 0, len(ts))
	for _, t := range ts {
		tools = append(tools, db.MCPTool{Name: t.Name(), Description: t.Description()})
	}
	if err := s.m.pg.SaveMCPTools(m.ID, tools); err != nil {
		return err
	}
	log.Printf("[mcp] %s discovered %d tools and cached them", m.Name, len(tools))
	return nil
}

// discoverEmptyMCPsOnStartup fills the tool cache for any enabled MCP that has none
// yet (notably the seeded browser MCP on first run). Runs sequentially in one
// goroutine so we never spawn many stdio servers at once, and never blocks
// startup. Best-effort: a failure leaves the cache empty to retry next start.
func (s *Server) discoverEmptyMCPsOnStartup() {
	servers, err := s.m.pg.ListMCP()
	if err != nil {
		log.Printf("[mcp] startup auto-discovery: failed to read the list: %v", err)
		return
	}
	for _, m := range servers {
		if !m.Enabled || len(m.Tools) > 0 || sandboxBlocksStdioMCP(m) {
			continue
		}
		ctx, cancel := context.WithTimeout(s.ctx, 90*time.Second)
		if err := s.discoverAndCacheMCP(ctx, m); err != nil {
			log.Printf("[mcp] startup auto-discovery of %s failed: %v", m.Name, err)
		}
		cancel()
	}
}
