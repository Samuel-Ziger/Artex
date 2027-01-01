package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/BaaRai/NeuroArtex/agent"
	"github.com/BaaRai/NeuroArtex/evasion"
	"github.com/BaaRai/NeuroArtex/lolbins"
	"github.com/BaaRai/NeuroArtex/oob"
	"github.com/BaaRai/NeuroArtex/stealth"

	actool "github.com/Autumn-27/norma/tool"
)

// ToolsBridge creates CoreTool instances from NeuroArtex capabilities so they
// can be injected into the ARTEX worker via extraTools. The worker's LLM agent
// then decides when to call them based on the task context.
type ToolsBridge struct {
	mu           sync.RWMutex
	offensive    *OffensiveCapabilities
	enhanced     *EnhancedCapabilities
	c2Bridge     *C2ToolsBridge
	skillsDir    string
	enabledTools map[string]bool
}

func NewToolsBridge(oc *OffensiveCapabilities, ec *EnhancedCapabilities, skillsDir string) *ToolsBridge {
	workDir := "."
	if skillsDir != "" && skillsDir != "testdata" {
		workDir = filepath.Dir(skillsDir)
	}
	c2Bridge := NewC2ToolsBridge(workDir)
	tb := &ToolsBridge{
		offensive:    oc,
		enhanced:     ec,
		c2Bridge:     c2Bridge,
		skillsDir:    skillsDir,
		enabledTools: make(map[string]bool),
	}
	if oc != nil {
		oc.Native = c2Bridge.nativeExecFunc()
	}
	return tb
}

// SetC2ConfigPath points C2 tools at the server's canonical c2-config.json.
func (tb *ToolsBridge) SetC2ConfigPath(path string) {
	if tb.c2Bridge != nil {
		tb.c2Bridge.SetConfigPath(path)
	}
}

func (tb *ToolsBridge) SetEnabled(toolName string, enabled bool) {
	tb.mu.Lock()
	defer tb.mu.Unlock()
	tb.enabledTools[toolName] = enabled
}

func (tb *ToolsBridge) isEnabled(name string) bool {
	tb.mu.RLock()
	defer tb.mu.RUnlock()
	enabled, ok := tb.enabledTools[name]
	return ok && enabled
}

func (tb *ToolsBridge) EnableAll() {
	tb.mu.Lock()
	defer tb.mu.Unlock()
	for _, name := range allToolNames {
		tb.enabledTools[name] = true
	}
}

var allToolNames = []string{
	"shield_scan", "stealth_request", "evasive_payloads",
	"edr_check", "oob_listener",
	"adversary_profile", "ics_skill", "lolbin_lookup",
	"credential_correlate", "ad_path", "cloud_chain",
	"c2_ops", "tool_install", "skill_loader",
	"honeypot_detect",
}

// ExtraTools returns CoreTool instances to pass to agent.NewWorker's extra parameter.
func (tb *ToolsBridge) ExtraTools() []actool.CoreTool {
	var tools []actool.CoreTool
	type entry struct {
		name string
		fn   func() actool.CoreTool
		need interface{}
	}
	entries := []entry{
		{"shield_scan", tb.shieldScanTool, tb.enhanced},
		{"stealth_request", tb.stealthRequestTool, tb.enhanced},
		{"evasive_payloads", tb.evasivePayloadsTool, tb.enhanced},
		{"edr_check", tb.edrCheckTool, tb.offensive},
		{"oob_listener", tb.oobListenerTool, tb.offensive},
		{"adversary_profile", tb.adversaryProfileTool, nil},
		{"ics_skill", tb.icsSkillTool, nil},
		{"lolbin_lookup", tb.lolbinLookupTool, tb.offensive},
		{"credential_correlate", tb.credentialCorrelateTool, tb.offensive},
		{"ad_path", tb.adPathTool, tb.offensive},
		{"cloud_chain", tb.cloudChainTool, tb.offensive},
		{"skill_loader", tb.skillLoaderTool, nil},
		{"honeypot_detect", tb.honeypotDetectTool, nil},
	}
	for _, e := range entries {
		if tb.isEnabled(e.name) && (e.need != nil || e.name == "adversary_profile" || e.name == "ics_skill" || e.name == "skill_loader" || e.name == "honeypot_detect") {
			tools = append(tools, e.fn())
		}
	}
	if tb.isEnabled("c2_ops") && tb.c2Bridge != nil {
		tools = append(tools, tb.c2Bridge.ExtraTools()...)
	}
	return tools
}

// --- Tools ---

func (tb *ToolsBridge) shieldScanTool() actool.CoreTool {
	return actool.Build(actool.Spec{
		Name:        "neuroartex_shield_scan",
		Description: "Scan text for prompt injection attempts before processing untrusted tool output from a target.",
		Schema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"content": map[string]any{"type": "string", "description": "The text to scan for prompt injection"},
				"source":  map[string]any{"type": "string", "description": "Where this text came from (hostname, tool name)"},
			},
			"required": []string{"content"},
		},
		ReadOnly:   func(_ json.RawMessage) bool { return true },
		Concurrent: func(_ json.RawMessage) bool { return true },
		Run: func(_ context.Context, input json.RawMessage, _ *actool.ToolContext) (actool.Result, error) {
			var args struct {
				Content string `json:"content"`
				Source  string `json:"source"`
			}
			if err := json.Unmarshal(input, &args); err != nil {
				return actool.Errorf("invalid input"), nil
			}
			sanitized, detections := tb.enhanced.ShieldMiddleware(args.Source, args.Content)
			out := map[string]any{"clean": len(detections) == 0, "detections": detections, "sanitized": sanitized}
			b, _ := json.MarshalIndent(out, "", "  ")
			return actool.Text(string(b)), nil
		},
	})
}

func (tb *ToolsBridge) stealthRequestTool() actool.CoreTool {
	return actool.Build(actool.Spec{
		Name:        "neuroartex_stealth_request",
		Description: "Build an HTTP request with proxy rotation and TLS fingerprint impersonation. Use when the target has anti-bot protection (Cloudflare, Akamai, DataDome).",
		Schema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"url":         map[string]any{"type": "string", "description": "Target URL"},
				"method":      map[string]any{"type": "string", "default": "GET"},
				"fingerprint": map[string]any{"type": "string", "description": "TLS profile: chrome120, firefox120, safari17, edge120, curl8", "default": "chrome120"},
			},
			"required": []string{"url"},
		},
		ReadOnly:   func(_ json.RawMessage) bool { return false },
		Concurrent: func(_ json.RawMessage) bool { return true },
		Run: func(_ context.Context, input json.RawMessage, _ *actool.ToolContext) (actool.Result, error) {
			var args struct {
				URL         string `json:"url"`
				Method      string `json:"method"`
				Fingerprint string `json:"fingerprint"`
			}
			if err := json.Unmarshal(input, &args); err != nil {
				return actool.Errorf("invalid input"), nil
			}
			if args.Method == "" {
				args.Method = "GET"
			}
			if args.Fingerprint == "" {
				args.Fingerprint = "chrome120"
			}
			se := tb.enhanced.Stealth
			_ = se.SetFingerprint(args.Fingerprint)
			req, err := se.BuildRequest(args.Method, args.URL, nil)
			if err != nil {
				return actool.Errorf("request build error"), nil
			}
			proxy, _ := se.GetProxy()
			out := map[string]any{
				"method": args.Method, "url": args.URL, "fingerprint": args.Fingerprint,
				"user_agent": req.Header.Get("User-Agent"),
				"proxy":      fmt.Sprintf("%v", proxy),
				"headers":    req.Header,
			}
			b, _ := json.MarshalIndent(out, "", "  ")
			return actool.Text(string(b)), nil
		},
	})
}

func (tb *ToolsBridge) evasivePayloadsTool() actool.CoreTool {
	return actool.Build(actool.Spec{
		Name:        "neuroartex_evasive_payloads",
		Description: "Generate WAF-bypassing payloads for XSS, SQLi, CMDi, SSRF, XXE, SSTI, path traversal. Use when standard payloads are blocked.",
		Schema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"vuln_type": map[string]any{"type": "string", "enum": []string{"xss", "sqli", "cmdi", "ssrf", "xxe", "ssti", "path_traversal"}},
				"context":   map[string]any{"type": "string", "description": "XSS: attribute/tag/script. SQLi: mysql/postgres. SSTI: jinja2/twig. CMDi: linux/windows."},
				"waf_type":  map[string]any{"type": "string", "description": "WAF to bypass: cloudflare, akamai, modsecurity, f5, imperva, barracuda, sucuri, aws_waf"},
			},
			"required": []string{"vuln_type"},
		},
		ReadOnly:   func(_ json.RawMessage) bool { return true },
		Concurrent: func(_ json.RawMessage) bool { return true },
		Run: func(_ context.Context, input json.RawMessage, _ *actool.ToolContext) (actool.Result, error) {
			var args struct {
				VulnType string `json:"vuln_type"`
				Context  string `json:"context"`
				WAFType  string `json:"waf_type"`
			}
			if err := json.Unmarshal(input, &args); err != nil {
				return actool.Errorf("invalid input"), nil
			}
			epg := tb.enhanced.PayloadGen
			var payloads []map[string]string
			ctx := args.Context
			switch args.VulnType {
			case "xss":
				if ctx == "" {
					ctx = "tag"
				}
				for _, p := range epg.GenerateXSS(ctx) {
					payloads = append(payloads, map[string]string{"payload": p.Encoded, "technique": p.Technique, "context": p.Context})
				}
			case "sqli":
				if ctx == "" {
					ctx = "mysql"
				}
				for _, p := range epg.GenerateSQLi(ctx) {
					payloads = append(payloads, map[string]string{"payload": p.Encoded, "technique": p.Technique})
				}
			case "cmdi":
				if ctx == "" {
					ctx = "linux"
				}
				for _, p := range epg.GenerateCMDi(ctx) {
					payloads = append(payloads, map[string]string{"payload": p.Encoded, "technique": p.Technique})
				}
			case "ssrf":
				for _, p := range epg.GenerateSSRF() {
					payloads = append(payloads, map[string]string{"payload": p.Encoded, "technique": p.Technique})
				}
			case "xxe":
				for _, p := range epg.GenerateXXE() {
					payloads = append(payloads, map[string]string{"payload": p.Encoded, "technique": p.Technique})
				}
			case "ssti":
				if ctx == "" {
					ctx = "jinja2"
				}
				for _, p := range epg.GenerateSSTI(ctx) {
					payloads = append(payloads, map[string]string{"payload": p.Encoded, "technique": p.Technique})
				}
			case "path_traversal":
				for _, p := range epg.GeneratePathTraversal() {
					payloads = append(payloads, map[string]string{"payload": p.Encoded, "technique": p.Technique})
				}
			default:
				return actool.Errorf("unknown vuln_type: " + args.VulnType), nil
			}
			if args.WAFType != "" && len(payloads) > 0 {
				var wafPayloads []map[string]string
				for _, p := range payloads {
					for _, bp := range epg.ApplyWAFBypass(p["payload"], args.WAFType) {
						wafPayloads = append(wafPayloads, map[string]string{"payload": bp, "technique": p["technique"], "waf": args.WAFType})
					}
				}
				payloads = append(payloads, wafPayloads...)
			}
			if len(payloads) > 20 {
				payloads = payloads[:20]
			}
			b, _ := json.MarshalIndent(map[string]any{"vuln_type": args.VulnType, "count": len(payloads), "payloads": payloads}, "", "  ")
			return actool.Text(string(b)), nil
		},
	})
}

func (tb *ToolsBridge) edrCheckTool() actool.CoreTool {
	return actool.Build(actool.Spec{
		Name:        "neuroartex_edr_check",
		Description: "Check a technique's evasion score against a detected EDR. Use BEFORE executing any exploit or post-exploitation technique on a host where an EDR is present.",
		Schema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"technique": map[string]any{"type": "string", "description": "Technique to check (e.g. mimikatz, process_hollowing)"},
				"edr_name":  map[string]any{"type": "string", "description": "EDR product: crowdstrike, sentinelone, defender, carbon_black, cylance, sophos"},
			},
			"required": []string{"technique", "edr_name"},
		},
		ReadOnly:   func(_ json.RawMessage) bool { return true },
		Concurrent: func(_ json.RawMessage) bool { return true },
		Run: func(_ context.Context, input json.RawMessage, _ *actool.ToolContext) (actool.Result, error) {
			var args struct {
				Technique string `json:"technique"`
				EDRName   string `json:"edr_name"`
			}
			if err := json.Unmarshal(input, &args); err != nil {
				return actool.Errorf("invalid input"), nil
			}
			edr := tb.offensive.EDR
			scoreResult := edr.Score(args.Technique, args.EDRName)
			recs := edr.Recommend(evasion.EDRProfile{Name: args.EDRName})
			scoreVal := 0
			risk := "unknown"
			if scoreResult != nil {
				scoreVal = int(scoreResult.Score)
				risk = riskLevel(scoreVal)
			}
			out := map[string]any{
				"technique": args.Technique, "edr": args.EDRName,
				"evasion_score": scoreVal, "risk_level": risk,
				"detection_risk":  scoreResult,
				"recommendations": recs,
			}
			b, _ := json.MarshalIndent(out, "", "  ")
			return actool.Text(string(b)), nil
		},
	})
}

func riskLevel(score int) string {
	switch {
	case score >= 80:
		return "low_risk"
	case score >= 50:
		return "medium_risk"
	case score >= 20:
		return "high_risk"
	default:
		return "critical_risk"
	}
}

func (tb *ToolsBridge) oobListenerTool() actool.CoreTool {
	return actool.Build(actool.Spec{
		Name:        "neuroartex_oob_listener",
		Description: "Allocate an out-of-band URL for blind vulnerability testing (blind XSS, SSRF, XXE, SQLi). Inject the URL and poll later to confirm the vuln.",
		Schema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"protocol": map[string]any{"type": "string", "enum": []string{"http", "dns", "smtp", "ldap"}, "default": "http"},
				"tag":      map[string]any{"type": "string", "description": "Label for this listener (e.g. blind_xss_login)"},
			},
			"required": []string{"tag"},
		},
		ReadOnly:   func(_ json.RawMessage) bool { return false },
		Concurrent: func(_ json.RawMessage) bool { return true },
		Run: func(ctx context.Context, input json.RawMessage, _ *actool.ToolContext) (actool.Result, error) {
			var args struct {
				Protocol string `json:"protocol"`
				Tag      string `json:"tag"`
			}
			if err := json.Unmarshal(input, &args); err != nil {
				return actool.Errorf("invalid input"), nil
			}
			if args.Protocol == "" {
				args.Protocol = "http"
			}
			if tb.offensive == nil || tb.offensive.OOB == nil {
				return actool.Errorf("OOB server not configured — set ARTEX_OOB_HTTP_ADDR and ARTEX_OOB_PUBLIC_BASE_URL"), nil
			}
			ri := agent.RunInfoFrom(ctx)
			if ri.TaskID <= 0 {
				return actool.Errorf("OOB listener requires task context"), nil
			}
			probe, err := tb.offensive.OOB.Allocate(strconv.FormatInt(ri.TaskID, 10), ri.IntentID, args.Tag)
			if err != nil {
				return actool.Errorf("OOB allocation failed: " + err.Error()), nil
			}
			out := map[string]any{
				"callback_url": probe.CallbackURL, "token": probe.Token,
				"protocol": args.Protocol, "tag": args.Tag,
				"intent_id": probe.IntentID,
				"usage":     "Inject this URL into the target. The OOB server records any callback.",
			}
			b, _ := json.MarshalIndent(out, "", "  ")
			return actool.Text(string(b)), nil
		},
	})
}

func (tb *ToolsBridge) adversaryProfileTool() actool.CoreTool {
	return actool.Build(actool.Spec{
		Name:        "neuroartex_adversary_profile",
		Description: "Load an adversary emulation profile (APT group TTPs) for threat actor emulation. Available: apt28, apt29, apt41, lazarus, volt-typhoon, salt-typhoon, fin7, scattered-spider, lockbit, alphv-blackcat, sandworm, turla, apt40, kimsuky, rhysida.",
		Schema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"actor": map[string]any{"type": "string", "description": "APT slug (e.g. apt29-cozy-bear)"},
				"list":  map[string]any{"type": "boolean", "description": "List all available profiles"},
			},
		},
		ReadOnly:   func(_ json.RawMessage) bool { return true },
		Concurrent: func(_ json.RawMessage) bool { return true },
		Run: func(_ context.Context, input json.RawMessage, _ *actool.ToolContext) (actool.Result, error) {
			var args struct {
				Actor string `json:"actor"`
				List  bool   `json:"list"`
			}
			if err := json.Unmarshal(input, &args); err != nil {
				return actool.Errorf("invalid input"), nil
			}
			dir := filepath.Join(tb.skillsDir, "adversary-emulation")
			if args.List || args.Actor == "" {
				return listSkillDir(dir, "profiles")
			}
			return loadSkillFile(dir, args.Actor)
		},
	})
}

func (tb *ToolsBridge) icsSkillTool() actool.CoreTool {
	return actool.Build(actool.Spec{
		Name:        "neuroartex_ics_skill",
		Description: "Load an ICS/OT testing skill for industrial protocol attacks. Available: modbus-tcp, opcua, s7comm, bacnet, profinet, dnp3, ethernetip-cip, ics-network-mapping, scada-hmi, plc-firmware.",
		Schema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"protocol": map[string]any{"type": "string", "description": "ICS protocol (e.g. modbus-tcp, s7comm)"},
				"list":     map[string]any{"type": "boolean", "description": "List all available ICS skills"},
			},
		},
		ReadOnly:   func(_ json.RawMessage) bool { return true },
		Concurrent: func(_ json.RawMessage) bool { return true },
		Run: func(_ context.Context, input json.RawMessage, _ *actool.ToolContext) (actool.Result, error) {
			var args struct {
				Protocol string `json:"protocol"`
				List     bool   `json:"list"`
			}
			if err := json.Unmarshal(input, &args); err != nil {
				return actool.Errorf("invalid input"), nil
			}
			dir := filepath.Join(tb.skillsDir, "ics-ot")
			if args.List || args.Protocol == "" {
				return listSkillDir(dir, "skills")
			}
			return loadSkillFile(dir, args.Protocol)
		},
	})
}

func (tb *ToolsBridge) lolbinLookupTool() actool.CoreTool {
	return actool.Build(actool.Spec{
		Name:        "neuroartex_lolbin_lookup",
		Description: "Look up Living-off-the-Land binaries. Use when you need to execute without dropping custom tools. Prefer LOLBins when stealth is a priority.",
		Schema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"os":      map[string]any{"type": "string", "enum": []string{"windows", "linux", "macos"}},
				"purpose": map[string]any{"type": "string", "description": "What you need (download, execute, bypass_applocker, dump_creds)"},
				"query":   map[string]any{"type": "string", "description": "Free-text search across all LOLBins"},
			},
			"required": []string{"os"},
		},
		ReadOnly:   func(_ json.RawMessage) bool { return true },
		Concurrent: func(_ json.RawMessage) bool { return true },
		Run: func(_ context.Context, input json.RawMessage, _ *actool.ToolContext) (actool.Result, error) {
			var args struct {
				OS      string `json:"os"`
				Purpose string `json:"purpose"`
				Query   string `json:"query"`
			}
			if err := json.Unmarshal(input, &args); err != nil {
				return actool.Errorf("invalid input"), nil
			}
			catalog := tb.offensive.LOLBins
			var results interface{}
			if args.Query != "" {
				results = catalog.Search(args.Query)
			} else if args.Purpose != "" {
				results = catalog.FindForPurpose(lolbins.BinaryPurpose(args.Purpose), lolbins.Platform(args.OS))
			} else {
				results = catalog.List(lolbins.Platform(args.OS))
			}
			b, _ := json.MarshalIndent(map[string]any{"os": args.OS, "results": results}, "", "  ")
			return actool.Text(string(b)), nil
		},
	})
}

func (tb *ToolsBridge) credentialCorrelateTool() actool.CoreTool {
	return actool.Build(actool.Spec{
		Name:        "neuroartex_credential_correlate",
		Description: "Correlate collected credentials to find password reuse and spray targets. Use after a credential dump.",
		Schema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"action": map[string]any{"type": "string", "enum": []string{"correlate", "stats"}},
			},
			"required": []string{"action"},
		},
		ReadOnly:   func(_ json.RawMessage) bool { return true },
		Concurrent: func(_ json.RawMessage) bool { return true },
		Run: func(_ context.Context, input json.RawMessage, _ *actool.ToolContext) (actool.Result, error) {
			var args struct {
				Action string `json:"action"`
			}
			if err := json.Unmarshal(input, &args); err != nil {
				return actool.Errorf("invalid input"), nil
			}
			ci := tb.offensive.CredInt
			switch args.Action {
			case "correlate":
				r := ci.Correlate()
				b, _ := json.MarshalIndent(r, "", "  ")
				return actool.Text(string(b)), nil
			case "stats":
				s := ci.GetStats()
				b, _ := json.MarshalIndent(s, "", "  ")
				return actool.Text(string(b)), nil
			default:
				return actool.Errorf("unknown action: " + args.Action), nil
			}
		},
	})
}

func (tb *ToolsBridge) skillLoaderTool() actool.CoreTool {
	return actool.Build(actool.Spec{
		Name:        "neuroartex_skill",
		Description: "Load any NeuroArtex skill by category and name. Skills contain real commands, TTPs, and step-by-step procedures. Categories: ad-*, api-*, cloud-*, container-*, defense-evasion, exfiltration, multi-pivot, adversary-emulation, ics-ot, decoy-honeypot-detection, opsec, c2-operations, phishing, and 50+ more. Use list:true to see all.",
		Schema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"category": map[string]any{"type": "string", "description": "Skill category directory (e.g. defense-evasion, cloud-assessment, multi-pivot)"},
				"name":     map[string]any{"type": "string", "description": "Skill file name without .md extension"},
				"list":     map[string]any{"type": "boolean", "description": "List all skill categories and their contents"},
			},
		},
		ReadOnly:   func(_ json.RawMessage) bool { return true },
		Concurrent: func(_ json.RawMessage) bool { return true },
		Run: func(_ context.Context, input json.RawMessage, _ *actool.ToolContext) (actool.Result, error) {
			var args struct {
				Category string `json:"category"`
				Name     string `json:"name"`
				List     bool   `json:"list"`
			}
			if err := json.Unmarshal(input, &args); err != nil {
				return actool.Errorf("invalid input"), nil
			}
			if args.List || (args.Category == "" && args.Name == "") {
				return tb.listAllSkills()
			}
			if args.Category != "" && args.Name == "" {
				dir := filepath.Join(tb.skillsDir, args.Category)
				return listSkillDir(dir, args.Category)
			}
			if args.Category != "" {
				return loadSkillFile(filepath.Join(tb.skillsDir, args.Category), args.Name)
			}
			// Search across all categories
			entries, _ := os.ReadDir(tb.skillsDir)
			for _, e := range entries {
				if !e.IsDir() {
					continue
				}
				path := filepath.Join(tb.skillsDir, e.Name(), args.Name+".md")
				if data, err := os.ReadFile(path); err == nil {
					return actool.Text(string(data)), nil
				}
			}
			return actool.Errorf("skill not found: " + args.Name + " — use list:true"), nil
		},
	})
}

func (tb *ToolsBridge) listAllSkills() (actool.Result, error) {
	entries, err := os.ReadDir(tb.skillsDir)
	if err != nil {
		return actool.Text("no skills directory found"), nil
	}
	cats := make(map[string][]string)
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		files, _ := os.ReadDir(filepath.Join(tb.skillsDir, e.Name()))
		var names []string
		for _, f := range files {
			if strings.HasSuffix(f.Name(), ".md") {
				names = append(names, strings.TrimSuffix(f.Name(), ".md"))
			}
		}
		if len(names) > 0 {
			cats[e.Name()] = names
		}
	}
	b, _ := json.MarshalIndent(map[string]any{"categories": cats, "total_categories": len(cats)}, "", "  ")
	return actool.Text(string(b)), nil
}

// helpers

func listSkillDir(dir, label string) (actool.Result, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return actool.Text(fmt.Sprintf("no %s found", label)), nil
	}
	var names []string
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".md") {
			names = append(names, strings.TrimSuffix(e.Name(), ".md"))
		}
	}
	b, _ := json.MarshalIndent(map[string]any{label: names, "count": len(names)}, "", "  ")
	return actool.Text(string(b)), nil
}

func loadSkillFile(dir, name string) (actool.Result, error) {
	slug := strings.ToLower(strings.ReplaceAll(name, " ", "-"))
	path := filepath.Join(dir, slug+".md")
	data, err := os.ReadFile(path)
	if err != nil {
		return actool.Errorf("skill not found: " + name + " — use list:true to see available options"), nil
	}
	return actool.Text(string(data)), nil
}

func (tb *ToolsBridge) honeypotDetectTool() actool.CoreTool {
	return actool.Build(actool.Spec{
		Name:        "neuroartex_honeypot_detect",
		Description: "Analyze a target for honeypot, decoy, and canary token indicators. Pass response headers, body content, host IP, and open ports. Returns a risk score, detected indicators, and recommendation on whether to proceed with testing.",
		Schema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"headers": map[string]any{"type": "object", "description": "HTTP response headers as key-value pairs"},
				"body":    map[string]any{"type": "string", "description": "Response body content to scan for canary tokens and deception signatures"},
				"host":    map[string]any{"type": "string", "description": "Target IP or hostname for DNS-based detection"},
				"ports":   map[string]any{"type": "array", "items": map[string]any{"type": "integer"}, "description": "List of open ports on the target"},
			},
		},
		ReadOnly:   func(_ json.RawMessage) bool { return true },
		Concurrent: func(_ json.RawMessage) bool { return true },
		Run: func(_ context.Context, input json.RawMessage, _ *actool.ToolContext) (actool.Result, error) {
			var args struct {
				Headers map[string]string `json:"headers"`
				Body    string            `json:"body"`
				Host    string            `json:"host"`
				Ports   []int             `json:"ports"`
			}
			if err := json.Unmarshal(input, &args); err != nil {
				return actool.Errorf("invalid input"), nil
			}
			if args.Headers == nil {
				args.Headers = make(map[string]string)
			}
			result := stealth.DetectHoneypot(args.Headers, args.Body, args.Host, args.Ports)
			out, _ := json.MarshalIndent(result, "", "  ")
			return actool.Text(string(out)), nil
		},
	})
}

var (
	_                  = oob.MultiOOBConfig{}
	_                  = evasion.EDRProfile{}
	_ lolbins.Platform = ""
)

// adPathTool executes an Active Directory attack path step-by-step through a
// native C2 session. The agent supplies the C2 session and the path endpoints;
// optional credentials populate the technique commands.
func (tb *ToolsBridge) adPathTool() actool.CoreTool {
	return actool.Build(actool.Spec{
		Name:        "neuroartex_ad_path",
		Description: "Execute an Active Directory attack path on the target through a native C2 session. Computes the shortest path from source to target, then runs each technique's command on the beacon and reports real per-step output and exit codes.",
		Schema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"c2":       map[string]any{"type": "string", "description": "C2 adapter name (default: the configured default native adapter)"},
				"session":  map[string]any{"type": "string", "description": "Active native C2 session ID (from neuroartex_c2_sessions)"},
				"source":   map[string]any{"type": "string", "description": "Starting AD object name or SID"},
				"target":   map[string]any{"type": "string", "description": "Goal AD object name or SID"},
				"domain":   map[string]any{"type": "string", "description": "AD domain, e.g. corp.local"},
				"username": map[string]any{"type": "string", "description": "Username used by the technique commands"},
				"hash":     map[string]any{"type": "string", "description": "NTLM/AES hash when authenticating with a hash"},
				"password": map[string]any{"type": "string", "description": "Password when authenticating with a password"},
				"ticket":   map[string]any{"type": "string", "description": "Path to a ticket file for pass-the-ticket"},
				"restrict": map[string]any{"type": "boolean", "description": "Use restricted admin mode where applicable"},
			},
			"required": []string{"session", "source", "target"},
		},
		ReadOnly:   func(_ json.RawMessage) bool { return false },
		Concurrent: func(_ json.RawMessage) bool { return false },
		Run: func(_ context.Context, input json.RawMessage, _ *actool.ToolContext) (actool.Result, error) {
			var args struct {
				C2       string `json:"c2"`
				Session  string `json:"session"`
				Source   string `json:"source"`
				Target   string `json:"target"`
				Domain   string `json:"domain"`
				Username string `json:"username"`
				Hash     string `json:"hash"`
				Password string `json:"password"`
				Ticket   string `json:"ticket"`
				Restrict bool   `json:"restrict"`
			}
			if err := json.Unmarshal(input, &args); err != nil {
				return actool.Errorf("invalid input"), nil
			}
			res := tb.offensive.execADPath(TaskContext{Params: map[string]any{
				"action": "execute_path", "c2": args.C2, "session": args.Session,
				"source": args.Source, "target": args.Target,
				"domain": args.Domain, "username": args.Username, "hash": args.Hash,
				"password": args.Password, "ticket": args.Ticket, "restrict": args.Restrict,
			}})
			return capabilityToolResult(res), nil
		},
	})
}

// cloudChainTool executes a cloud privilege escalation chain through a native
// C2 session. The permission set drives which chain is selected.
func (tb *ToolsBridge) cloudChainTool() actool.CoreTool {
	return actool.Build(actool.Spec{
		Name:        "neuroartex_cloud_chain",
		Description: "Execute a cloud privilege escalation chain on the target through a native C2 session. Selects a chain matching the supplied permissions, then runs each step's CLI command on the beacon and reports real per-step output and exit codes.",
		Schema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"c2":       map[string]any{"type": "string", "description": "C2 adapter name (default: the configured default native adapter)"},
				"session":  map[string]any{"type": "string", "description": "Active native C2 session ID (from neuroartex_c2_sessions)"},
				"provider": map[string]any{"type": "string", "description": "Cloud provider: aws, azure or gcp", "enum": []string{"aws", "azure", "gcp"}},
				"perms":    map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Permissions the compromised identity currently has (e.g. iam:AttachUserPolicy)"},
			},
			"required": []string{"session", "provider", "perms"},
		},
		ReadOnly:   func(_ json.RawMessage) bool { return false },
		Concurrent: func(_ json.RawMessage) bool { return false },
		Run: func(_ context.Context, input json.RawMessage, _ *actool.ToolContext) (actool.Result, error) {
			var args struct {
				C2       string   `json:"c2"`
				Session  string   `json:"session"`
				Provider string   `json:"provider"`
				Perms    []string `json:"perms"`
			}
			if err := json.Unmarshal(input, &args); err != nil {
				return actool.Errorf("invalid input"), nil
			}
			res := tb.offensive.execCloudPrivesc(TaskContext{Params: map[string]any{
				"action": "execute_chain", "c2": args.C2, "session": args.Session,
				"provider": args.Provider, "perms": args.Perms,
			}})
			return capabilityToolResult(res), nil
		},
	})
}

// capabilityToolResult renders a capability result as JSON tool output.
func capabilityToolResult(res *CapabilityResult) actool.Result {
	out := map[string]any{
		"ok":       res.Success,
		"data":     res.Data,
		"findings": res.Findings,
	}
	if res.Error != "" {
		out["error"] = res.Error
	}
	b, _ := json.MarshalIndent(out, "", "  ")
	return actool.Text(string(b))
}
