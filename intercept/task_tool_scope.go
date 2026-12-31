package intercept

import (
	"context"
	"encoding/json"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/BaaRai/NeuroArtex/db"
)

var explicitHTTPURL = regexp.MustCompile(`https?://[^\s"'<>]+`)
var explicitIPv4 = regexp.MustCompile(`\b(?:\d{1,3}\.){3}\d{1,3}\b`)

// CheckTaskToolScope rejects explicit out-of-scope network targets in shell and
// MCP calls. It is a defense-in-depth check, not a kernel egress sandbox.
func (i *Interceptor) CheckTaskToolScope(ctx context.Context, toolName string, raw json.RawMessage, gateActive bool) (bool, string) {
	taskStr, _ := taskInfoFromCtx(ctx)
	taskID, err := strconv.ParseInt(taskStr, 10, 64)
	if err != nil || taskID <= 0 {
		return true, ""
	}
	// These MCPs run outside the task's network namespace. Their active network
	// calls (and nested Codex tool execution) cannot be constrained by the scoped
	// HTTP proxy, so task agents must use task-scoped tools for those actions.
	switch toolName {
	case "mcp__codex-mind__port_scan", "mcp__codex-mind__read_url", "mcp__codex-sol-daybreak__run_sol_daybreak":
		return false, "ferramenta externa sem proxy de escopo; use ferramentas HTTP da tarefa ou o agente Daybreak configurado"
	}
	if toolName == "shell_open" || toolName == "shell_send" {
		return false, "shell interativo indisponível em tarefas com isolamento de rede; use Bash com comando não interativo"
	}
	if toolName != "Bash" && toolName != "shell_open" && toolName != "shell_send" && toolName != "WebFetch" && !strings.HasPrefix(toolName, "mcp__") {
		return true, ""
	}
	var body any
	if json.Unmarshal(raw, &body) != nil {
		return true, ""
	}
	values := []string{}
	if toolName == "Bash" || toolName == "shell_open" || toolName == "shell_send" {
		command := ""
		if m, ok := body.(map[string]any); ok {
			command, _ = m["command"].(string)
			if command == "" {
				command, _ = m["text"].(string)
			}
		}
		for _, match := range explicitHTTPURL.FindAllString(command, 32) {
			values = append(values, strings.TrimRight(match, `.,;)]}`))
		}
		if likelyNetworkCommand(command) {
			for _, match := range explicitIPv4.FindAllString(command, 32) {
				if net.ParseIP(match) != nil {
					values = append(values, match)
				}
			}
		}
	} else {
		collectExplicitTargets(body, "", &values, 0)
	}
	if len(values) == 0 {
		return true, ""
	}
	// When the session target gate is active it evaluates these same asset/task
	// rules with richer handling (approval, pins, audit, TARGET_* messages) and is
	// authoritative for target scope, so this explicit-target pre-check steps aside
	// to avoid preempting the gate's decision with a coarser block. It stays the
	// fallback scope enforcement when the gate is off. The tool-isolation blocks
	// above apply regardless of the gate.
	if gateActive {
		return true, ""
	}
	// The asset and task scope rules live in the database; with no database wired
	// (tests, or a target-gate-only guard) there is nothing to enforce here. This
	// stays a defense-in-depth check, so default to in-scope rather than panic on a
	// nil handle. The tool-isolation blocks above do not touch the database.
	if i.db == nil {
		return true, ""
	}
	global, err := i.db.ListAssetInterceptRules()
	if err != nil {
		return false, "falha ao verificar bloqueios globais"
	}
	taskBlocks, taskAllows, err := i.db.Assets().TaskInterceptRulesSplit(taskID)
	if err != nil {
		return false, "falha ao verificar escopo da tarefa"
	}
	blocks := append(global, taskBlocks...)
	for _, value := range values {
		domains, ips, urls := scopeCandidates(value)
		if len(domains) == 0 && len(ips) == 0 && len(urls) == 0 {
			continue
		}
		if decision := db.EvaluateAssetGate(blocks, taskAllows, domains, ips, urls); !decision.Allowed {
			host := domains
			if len(host) == 0 {
				host = ips
			}
			if len(host) > 0 {
				return false, "alvo explícito fora do escopo: " + host[0]
			}
			return false, "URL explícita fora do escopo"
		}
	}
	return true, ""
}

func likelyNetworkCommand(command string) bool {
	fields := strings.Fields(strings.ToLower(command))
	if len(fields) == 0 {
		return false
	}
	switch strings.TrimPrefix(fields[0], "/usr/bin/") {
	case "curl", "wget", "nmap", "masscan", "ffuf", "httpx", "nikto", "sqlmap", "dig", "nc", "netcat", "openssl":
		return true
	}
	return false
}

func collectExplicitTargets(value any, key string, out *[]string, depth int) {
	if depth > 6 || len(*out) >= 32 {
		return
	}
	switch x := value.(type) {
	case map[string]any:
		for k, v := range x {
			collectExplicitTargets(v, strings.ToLower(k), out, depth+1)
		}
	case []any:
		for _, v := range x {
			collectExplicitTargets(v, key, out, depth+1)
		}
	case string:
		if !explicitTargetField(key) {
			return
		}
		if len(x) > 2048 {
			return
		}
		*out = append(*out, strings.TrimSpace(x))
	}
}

func explicitTargetField(key string) bool {
	switch key {
	case "url", "target", "target_url", "host", "hostname", "domain", "ip", "address", "endpoint", "base_url":
		return true
	}
	return false
}

func scopeCandidates(raw string) (domains, ips, urls []string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return
	}
	if u, err := url.Parse(raw); err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != "" {
		host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
		urls = append(urls, u.String())
		if net.ParseIP(host) != nil {
			ips = append(ips, host)
		} else {
			domains = append(domains, host)
		}
		return
	}
	if ip := net.ParseIP(raw); ip != nil {
		ips = append(ips, ip.String())
		return
	}
	if host, _, err := net.SplitHostPort(raw); err == nil {
		if ip := net.ParseIP(host); ip != nil {
			ips = append(ips, ip.String())
			return
		}
		if strings.Contains(host, ".") {
			domains = append(domains, strings.ToLower(host))
			return
		}
	}
	if strings.Contains(raw, "/") && !strings.HasPrefix(raw, "/") {
		raw = strings.SplitN(raw, "/", 2)[0]
	}
	if strings.Contains(raw, ".") && !strings.ContainsAny(raw, " /:@") {
		domains = append(domains, strings.ToLower(strings.TrimSuffix(raw, ".")))
	}
	return
}
