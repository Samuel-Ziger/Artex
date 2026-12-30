// Command neuroartex-mcp-server exposes a running NeuroArtex instance over
// the Model Context Protocol (MCP) JSON-RPC 2.0 stdio transport. It extends
// the base ARTEX MCP server with C2 management, mobile pentest, worker
// orchestration, and subscription tools, allowing Claude Code, OpenCode,
// Codex, Gemini CLI and other MCP-capable agents to drive NeuroArtex.
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/BaaRai/NeuroArtex/config"
)

const (
	protocolVersion  = "2024-11-05"
	serverName       = "neuroartex-mcp-server"
	serverVersion    = "1.0.0"
	maxRPCRequest    = 1 << 20
	maxHTTPBodyBytes = 512 << 10
	defaultTimeout   = 30 * time.Second
)

type apiClient struct {
	baseURL string
	token   string
	http    *http.Client
}

func newAPIClient(rawURL, token string) (*apiClient, error) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return nil, errors.New("NEUROARTEX_URL is required (for example http://127.0.0.1:8787)")
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("invalid NEUROARTEX_URL: %w", err)
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, errors.New("NEUROARTEX_URL must be an http:// or https:// URL with a host")
	}
	if u.User != nil {
		return nil, errors.New("NEUROARTEX_URL must not embed credentials")
	}
	base := strings.TrimRight(u.Scheme+"://"+u.Host+u.Path, "/")
	return &apiClient{
		baseURL: base,
		token:   strings.TrimSpace(token),
		http: &http.Client{
			Timeout:       defaultTimeout,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}, nil
}

func (c *apiClient) do(ctx context.Context, method, path string, body any) (string, error) {
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return "", fmt.Errorf("marshal request: %w", err)
		}
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, r)
	if err != nil {
		return "", errors.New(config.Redact(err.Error()))
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("request failed: %s", config.Redact(err.Error()))
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxHTTPBodyBytes+1))
	if err != nil {
		return "", fmt.Errorf("read response: %s", config.Redact(err.Error()))
	}
	truncated := len(raw) > maxHTTPBodyBytes
	if truncated {
		raw = raw[:maxHTTPBodyBytes]
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		snippet := strings.TrimSpace(string(raw))
		if len(snippet) > 512 {
			snippet = snippet[:512] + "..."
		}
		return "", fmt.Errorf("NeuroArtex API HTTP %d: %s", resp.StatusCode, snippet)
	}
	out := string(raw)
	if truncated {
		out += "\n[response truncated at 512 KiB]"
	}
	return out, nil
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type toolAnnotations struct {
	ReadOnlyHint    bool `json:"readOnlyHint"`
	DestructiveHint bool `json:"destructiveHint"`
}

type mcpTool struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema map[string]any  `json:"inputSchema"`
	Annotations toolAnnotations `json:"annotations"`
}

type mcpServer struct {
	client *apiClient
	tools  []mcpTool
}

func newMCPServer(client *apiClient) *mcpServer {
	obj := func(props map[string]any, required ...string) map[string]any {
		m := map[string]any{"type": "object", "properties": props, "additionalProperties": false}
		if len(required) > 0 {
			m["required"] = required
		}
		return m
	}
	str := func(d string) map[string]any { return map[string]any{"type": "string", "description": d} }
	ro := toolAnnotations{ReadOnlyHint: true}
	wr := toolAnnotations{ReadOnlyHint: false}

	allTools := []mcpTool{
			// === Core ARTEX tools ===
			{Name: "neuroartex_health", Description: "Check NeuroArtex server health, version, and build info.", InputSchema: obj(map[string]any{}), Annotations: ro},
			{Name: "neuroartex_list_companies", Description: "List companies with IDs, scopes, and asset counts.", InputSchema: obj(map[string]any{}), Annotations: ro},
			{Name: "neuroartex_list_tasks", Description: "List penetration testing tasks.", InputSchema: obj(map[string]any{"company_id": str("optional company ID filter")}), Annotations: ro},
			{Name: "neuroartex_get_task", Description: "Get detailed metadata for a task.", InputSchema: obj(map[string]any{"task_id": str("numeric task ID")}, "task_id"), Annotations: ro},
			{Name: "neuroartex_create_task", Description: "Create a new pentest task with target, goal, and options.", InputSchema: obj(map[string]any{
				"name": str("display name"), "description": str("target scope and instructions"), "goal": str("security testing objective"),
				"turbo": map[string]any{"type": "boolean", "description": "auto-accept mode"},
			}, "description", "goal"), Annotations: wr},
			{Name: "neuroartex_list_findings", Description: "List vulnerability findings.", InputSchema: obj(map[string]any{"task_id": str("optional task ID filter")}), Annotations: ro},
			{Name: "neuroartex_get_task_report", Description: "Get vulnerability report for a task.", InputSchema: obj(map[string]any{"task_id": str("numeric task ID")}, "task_id"), Annotations: ro},

			// === C2 Management ===
			{Name: "neuroartex_c2_list", Description: "List configured C2 frameworks and their status.", InputSchema: obj(map[string]any{}), Annotations: ro},
			{Name: "neuroartex_c2_sessions", Description: "List active C2 sessions/agents across all configured frameworks.", InputSchema: obj(map[string]any{"c2": str("optional: filter by C2 name")}), Annotations: ro},
			{Name: "neuroartex_c2_execute", Description: "Execute a command on a C2 session.", InputSchema: obj(map[string]any{
				"c2": str("C2 framework name"), "session": str("session/agent ID"), "command": str("command to execute"),
			}, "c2", "session", "command"), Annotations: wr},
			{Name: "neuroartex_c2_generate", Description: "Generate a C2 payload/implant.", InputSchema: obj(map[string]any{
				"c2": str("C2 framework name"), "host": str("callback host"), "port": map[string]any{"type": "integer", "description": "callback port"},
				"protocol": str("protocol (https/http/smb)"), "os": str("target OS"), "arch": str("target arch"), "format": str("output format"),
			}, "c2", "host"), Annotations: wr},

			// === Mobile Pentest ===
			{Name: "neuroartex_mobile_scan", Description: "Upload and scan a mobile app (APK/IPA) with MobSF.", InputSchema: obj(map[string]any{
				"file_path": str("path to APK/IPA file"), "scan_type": str("apk, ipa, or zip"),
			}, "file_path"), Annotations: wr},
			{Name: "neuroartex_mobile_report", Description: "Get MobSF scan report.", InputSchema: obj(map[string]any{"scan_hash": str("scan hash from upload")}, "scan_hash"), Annotations: ro},
			{Name: "neuroartex_emulator_provision", Description: "Provision a mobile emulator (vphone, apksim, rea).", InputSchema: obj(map[string]any{
				"backend": str("emulator backend"), "platform": str("android or ios"), "image": str("device image"),
			}, "backend"), Annotations: wr},
			{Name: "neuroartex_emulator_start", Description: "Start a provisioned emulator.", InputSchema: obj(map[string]any{"emulator_id": str("emulator instance ID")}, "emulator_id"), Annotations: wr},
			{Name: "neuroartex_emulator_list", Description: "List emulator instances.", InputSchema: obj(map[string]any{}), Annotations: ro},
			{Name: "neuroartex_frida_inject", Description: "Inject a Frida hook script into a process.", InputSchema: obj(map[string]any{
				"target": str("process name or PID"), "script": str("builtin script name or custom JS"), "device": str("Frida device ID"),
			}, "target", "script"), Annotations: wr},
			{Name: "neuroartex_ida_analyze", Description: "Run IDA Pro analysis on a binary.", InputSchema: obj(map[string]any{
				"binary_path": str("path to binary"), "action": str("analyze, functions, decompile, strings, imports, exports"),
				"function": str("function name for decompile"),
			}, "binary_path"), Annotations: ro},

			// === Workers ===
			{Name: "neuroartex_workers_list", Description: "List active workers and their status.", InputSchema: obj(map[string]any{}), Annotations: ro},
			{Name: "neuroartex_workers_spawn", Description: "Spawn a new worker of a given type.", InputSchema: obj(map[string]any{
				"type": str("worker type: recon, exploit, c2, mobile, report, code_audit, etc."),
			}, "type"), Annotations: wr},
			{Name: "neuroartex_workers_submit", Description: "Submit a task to the worker pool.", InputSchema: obj(map[string]any{
				"worker_type": str("target worker type"), "payload": map[string]any{"type": "object", "description": "task payload"},
				"priority": map[string]any{"type": "integer", "description": "priority (1-10)"},
			}, "worker_type", "payload"), Annotations: wr},
			{Name: "neuroartex_workers_models", Description: "List model assignments per worker type.", InputSchema: obj(map[string]any{}), Annotations: ro},

			// === Workflows ===
			{Name: "neuroartex_workflow_create", Description: "Create a multi-step security testing workflow.", InputSchema: obj(map[string]any{
				"name": str("workflow name"), "steps": map[string]any{"type": "array", "description": "workflow steps"},
			}, "name", "steps"), Annotations: wr},
			{Name: "neuroartex_workflow_run", Description: "Execute a workflow.", InputSchema: obj(map[string]any{"workflow_id": str("workflow ID")}, "workflow_id"), Annotations: wr},
			{Name: "neuroartex_workflow_status", Description: "Get workflow status.", InputSchema: obj(map[string]any{"workflow_id": str("workflow ID")}, "workflow_id"), Annotations: ro},

			// === Skills & Agents ===
			{Name: "neuroartex_skills_list", Description: "List available offensive skills and agent definitions.", InputSchema: obj(map[string]any{"category": str("optional category filter")}), Annotations: ro},
			{Name: "neuroartex_agents_list", Description: "List available autonomous agent definitions from agents_md.", InputSchema: obj(map[string]any{"category": str("optional: ai, chains, code, container, infra, mobile, recon, vulns, meta")}), Annotations: ro},
	}
	// Por padrao anunciamos so as tools com rota real no backend. C2, mobile,
	// workers e workflows dependem de rotas/servicos ainda nao religados; defina
	// NEUROARTEX_MCP_EXPERIMENTAL=1 para expo-las no tools/list.
	experimental := func(name string) bool {
		for _, p := range []string{"neuroartex_c2_", "neuroartex_mobile_", "neuroartex_emulator_", "neuroartex_frida_", "neuroartex_ida_", "neuroartex_workers_", "neuroartex_workflow_"} {
			if strings.HasPrefix(name, p) {
				return true
			}
		}
		return false
	}
	tools := allTools
	if os.Getenv("NEUROARTEX_MCP_EXPERIMENTAL") == "" {
		tools = tools[:0]
		for _, t := range allTools {
			if !experimental(t.Name) {
				tools = append(tools, t)
			}
		}
	}
	return &mcpServer{client: client, tools: tools}
}

func (s *mcpServer) callTool(ctx context.Context, name string, rawArgs json.RawMessage) (string, error) {
	if len(bytes.TrimSpace(rawArgs)) == 0 {
		rawArgs = json.RawMessage(`{}`)
	}

	var args map[string]any
	if err := json.Unmarshal(rawArgs, &args); err != nil {
		return "", fmt.Errorf("invalid arguments: %w", err)
	}
	getStr := func(key string) string {
		if v, ok := args[key]; ok {
			return fmt.Sprintf("%v", v)
		}
		return ""
	}

	switch name {
	// Core
	case "neuroartex_health":
		return s.client.do(ctx, http.MethodGet, "/api/health", nil)
	case "neuroartex_list_companies":
		return s.client.do(ctx, http.MethodGet, "/api/companies", nil)
	case "neuroartex_list_tasks":
		path := "/api/tasks"
		if cid := getStr("company_id"); cid != "" {
			path += "?company=" + url.QueryEscape(cid)
		}
		return s.client.do(ctx, http.MethodGet, path, nil)
	case "neuroartex_get_task":
		return s.client.do(ctx, http.MethodGet, "/api/tasks/"+url.PathEscape(getStr("task_id")), nil)
	case "neuroartex_create_task":
		return s.client.do(ctx, http.MethodPost, "/api/tasks", args)
	case "neuroartex_list_findings":
		path := "/api/exploration/findings"
		if tid := getStr("task_id"); tid != "" {
			path += "?task=" + url.QueryEscape(tid)
		}
		return s.client.do(ctx, http.MethodGet, path, nil)
	case "neuroartex_get_task_report":
		return s.client.do(ctx, http.MethodGet, "/api/report?task="+url.QueryEscape(getStr("task_id")), nil)

	// C2
	case "neuroartex_c2_list":
		return s.client.do(ctx, http.MethodGet, "/api/c2", nil)
	case "neuroartex_c2_sessions":
		path := "/api/c2/sessions"
		if c2 := getStr("c2"); c2 != "" {
			path += "?c2=" + url.QueryEscape(c2)
		}
		return s.client.do(ctx, http.MethodGet, path, nil)
	case "neuroartex_c2_execute":
		return s.client.do(ctx, http.MethodPost, "/api/c2/execute", args)
	case "neuroartex_c2_generate":
		return s.client.do(ctx, http.MethodPost, "/api/c2/generate", args)

	// Mobile
	case "neuroartex_mobile_scan":
		return s.client.do(ctx, http.MethodPost, "/api/mobile/scan", args)
	case "neuroartex_mobile_report":
		return s.client.do(ctx, http.MethodGet, "/api/mobile/report/"+url.PathEscape(getStr("scan_hash")), nil)
	case "neuroartex_emulator_provision":
		return s.client.do(ctx, http.MethodPost, "/api/mobile/emulators", args)
	case "neuroartex_emulator_start":
		return s.client.do(ctx, http.MethodPost, "/api/mobile/emulators/"+url.PathEscape(getStr("emulator_id"))+"/start", nil)
	case "neuroartex_emulator_list":
		return s.client.do(ctx, http.MethodGet, "/api/mobile/emulators", nil)
	case "neuroartex_frida_inject":
		return s.client.do(ctx, http.MethodPost, "/api/mobile/frida/inject", args)
	case "neuroartex_ida_analyze":
		return s.client.do(ctx, http.MethodPost, "/api/mobile/ida/analyze", args)

	// Workers
	case "neuroartex_workers_list":
		return s.client.do(ctx, http.MethodGet, "/api/workers", nil)
	case "neuroartex_workers_spawn":
		return s.client.do(ctx, http.MethodPost, "/api/workers/spawn", args)
	case "neuroartex_workers_submit":
		return s.client.do(ctx, http.MethodPost, "/api/workers/tasks", args)
	case "neuroartex_workers_models":
		return s.client.do(ctx, http.MethodGet, "/api/workers/models", nil)

	// Workflows
	case "neuroartex_workflow_create":
		return s.client.do(ctx, http.MethodPost, "/api/workflows", args)
	case "neuroartex_workflow_run":
		return s.client.do(ctx, http.MethodPost, "/api/workflows/"+url.PathEscape(getStr("workflow_id"))+"/run", nil)
	case "neuroartex_workflow_status":
		return s.client.do(ctx, http.MethodGet, "/api/workflows/"+url.PathEscape(getStr("workflow_id")), nil)

	// Skills & Agents
	case "neuroartex_skills_list":
		path := "/api/skills"
		if cat := getStr("category"); cat != "" {
			path += "?category=" + url.QueryEscape(cat)
		}
		return s.client.do(ctx, http.MethodGet, path, nil)
	case "neuroartex_agents_list":
		path := "/api/agents"
		if cat := getStr("category"); cat != "" {
			path += "?category=" + url.QueryEscape(cat)
		}
		return s.client.do(ctx, http.MethodGet, path, nil)

	default:
		return "", fmt.Errorf("unknown tool: %s", name)
	}
}

func (s *mcpServer) handleRequest(ctx context.Context, req rpcRequest) *rpcResponse {
	isNotification := len(bytes.TrimSpace(req.ID)) == 0
	reply := func(result any, rpcErr *rpcError) *rpcResponse {
		if isNotification {
			return nil
		}
		return &rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: result, Error: rpcErr}
	}

	switch req.Method {
	case "initialize":
		return reply(map[string]any{
			"protocolVersion": protocolVersion,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": serverName, "version": serverVersion},
		}, nil)
	case "notifications/initialized", "notifications/cancelled":
		return nil
	case "ping":
		return reply(map[string]any{}, nil)
	case "tools/list":
		return reply(map[string]any{"tools": s.tools}, nil)
	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil || strings.TrimSpace(p.Name) == "" {
			return reply(nil, &rpcError{Code: -32602, Message: "invalid tools/call params"})
		}
		text, err := s.callTool(ctx, p.Name, p.Arguments)
		if err != nil {
			return reply(map[string]any{
				"content": []map[string]any{{"type": "text", "text": err.Error()}},
				"isError": true,
			}, nil)
		}
		return reply(map[string]any{
			"content": []map[string]any{{"type": "text", "text": text}},
		}, nil)
	default:
		return reply(nil, &rpcError{Code: -32601, Message: "method not found: " + req.Method})
	}
}

func (s *mcpServer) serve(ctx context.Context, in io.Reader, out io.Writer) error {
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 64*1024), maxRPCRequest)
	enc := json.NewEncoder(out)
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		var req rpcRequest
		if err := json.Unmarshal(line, &req); err != nil {
			if writeErr := enc.Encode(rpcResponse{
				JSONRPC: "2.0", ID: json.RawMessage("null"),
				Error: &rpcError{Code: -32700, Message: "parse error"},
			}); writeErr != nil {
				return writeErr
			}
			continue
		}
		if resp := s.handleRequest(ctx, req); resp != nil {
			if writeErr := enc.Encode(resp); writeErr != nil {
				return writeErr
			}
		}
	}
	return scanner.Err()
}

func main() {
	artexURL := os.Getenv("NEUROARTEX_URL")
	if artexURL == "" {
		artexURL = os.Getenv("ARTEX_URL")
	}
	artexToken := os.Getenv("NEUROARTEX_TOKEN")
	if artexToken == "" {
		artexToken = os.Getenv("ARTEX_TOKEN")
	}
	client, err := newAPIClient(artexURL, artexToken)
	if err != nil {
		fmt.Fprintln(os.Stderr, serverName+":", err)
		os.Exit(1)
	}
	_ = strconv.Itoa(0) // ensure strconv import
	srv := newMCPServer(client)
	if err := srv.serve(context.Background(), os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, serverName+":", err)
		os.Exit(1)
	}
}
