package server

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Autumn-27/artex/db"
	"github.com/Autumn-27/artex/mcphttp"
	"github.com/Autumn-27/artex/scopenet"
	"github.com/Autumn-27/norma/mcp"
	actool "github.com/Autumn-27/norma/tool"
)

// mcpClient is the shared surface of a connected MCP server (stdio, Streamable HTTP,
// or legacy SSE),
// so tools/list and cleanup are handled uniformly regardless of transport.
type mcpClient interface {
	Tools(context.Context) ([]actool.CoreTool, error)
	Close() error
}

// connectMCP 이 돌려주는 전송 설정 검증 오류 네 가지는 사용자 노출이다 —
// pgRefreshMCP(server_mgmt.go) 가 discoverAndCacheMCP 실패를
// writeErr(502, errMgmtToolDiscoverFail+err.Error()) 로 응답 본문에 그대로 싣는다.
// 다른 호출처(assembly.go 의 에이전트 조립·discoverEmptyMCPsOnStartup 시작 자동 발견·
// sync_scopesentry.go 동기화·pgSaveMCP 추가 직후 발견)는 전부 log.Printf 로만 남기거나
// 버려서 에이전트 두뇌 입력이 아니다. 그래서 한국어화한다. 전송 방식 enum
// (stdio/http/sse)과 URL 은 와이어 식별자라 원문을 유지하고, UI mcpPage(전송 방식·명령·
// 원격 URL)와 표기를 맞춘다.
const (
	errMCPStdioNoCommand      = "stdio 전송 방식에 명령이 없습니다"
	errMCPHTTPNoURL           = "http 전송 방식에 URL 이 없습니다"
	errMCPSSENoURL            = "sse 전송 방식에 URL 이 없습니다"
	errMCPUnknownTransportFmt = "알 수 없는 전송 방식입니다: %q"
)

// connectMCP dials one MCP server per its transport. Callers must Close the client.
func connectMCP(ctx context.Context, m *db.MCPServer) (mcpClient, error) {
	switch m.Transport {
	case "stdio":
		if m.Command == "" {
			return nil, errors.New(trMsg(errMCPStdioNoCommand))
		}
		return mcp.NewStdioClient(ctx, m.Name, m.Command, jsonStrMap(m.Env), jsonStrSlice(m.Args)...)
	case "http":
		if m.URL == "" {
			return nil, errors.New(trMsg(errMCPHTTPNoURL))
		}
		// env map doubles as HTTP headers (e.g. Authorization).
		return mcphttp.New(ctx, m.Name, m.URL, jsonStrMap(m.Env), m.Insecure)
	case "sse":
		if m.URL == "" {
			return nil, errors.New(trMsg(errMCPSSENoURL))
		}
		return mcphttp.NewSSE(ctx, m.Name, m.URL, jsonStrMap(m.Env), m.Insecure)
	default:
		return nil, fmt.Errorf(trMsg(errMCPUnknownTransportFmt), m.Transport)
	}
}

// connectMCPForTask isolates local stdio MCP subprocesses. HexStrike starts its
// backend and MCP adapter in the same task network namespace. Other listed
// service bridges still need their host-side backend or the Codex service.
func connectMCPForTask(ctx context.Context, m *db.MCPServer, database *db.DB, taskID int64) (mcpClient, error) {
	if taskID > 0 && (m.Transport == "http" || m.Transport == "sse") {
		return nil, errors.New("MCP HTTP/SSE remoto indisponível em tarefas com proxy de escopo: o serviço remoto não passa pela rede isolada da tarefa")
	}
	if taskID <= 0 || m.Transport != "stdio" || needsHostServiceNetwork(m.Name) {
		return connectMCP(ctx, m)
	}
	if m.Command == "" {
		return nil, errors.New(trMsg(errMCPStdioNoCommand))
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
	cl, err := connectMCP(ctx, m)
	if err != nil {
		return err
	}
	defer cl.Close()
	ts, err := cl.Tools(ctx)
	if err != nil {
		return err
	}
	tools := make([]db.MCPTool, 0, len(ts))
	for _, t := range ts {
		tools = append(tools, db.MCPTool{Name: t.Name(), Description: t.Description()})
	}
	if err := s.m.pg.SaveMCPTools(m.ID, tools); err != nil {
		return err
	}
	log.Printf(logT("[mcp] %s 에서 도구 %d개를 발견해 캐시했습니다"), m.Name, len(tools))
	return nil
}

// discoverEmptyMCPsOnStartup fills the tool cache for any enabled MCP that has none
// yet (notably the seeded browser MCP on first run). Runs sequentially in one
// goroutine so we never spawn many stdio servers (npx) at once, and never blocks
// startup. Best-effort: a failure leaves the cache empty to retry next start.
func (s *Server) discoverEmptyMCPsOnStartup() {
	servers, err := s.m.pg.ListMCP()
	if err != nil {
		log.Printf(logT("[mcp] 시작 시 자동 발견: 목록을 읽지 못했습니다: %v"), err)
		return
	}
	for _, m := range servers {
		if !m.Enabled || len(m.Tools) > 0 {
			continue
		}
		ctx, cancel := context.WithTimeout(s.ctx, 90*time.Second)
		if err := s.discoverAndCacheMCP(ctx, m); err != nil {
			log.Printf(logT("[mcp] 시작 시 %s 자동 발견에 실패했습니다: %v"), m.Name, err)
		}
		cancel()
	}
}
