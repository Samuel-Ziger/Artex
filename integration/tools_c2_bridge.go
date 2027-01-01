package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	actool "github.com/Autumn-27/norma/tool"
)

// C2ToolsBridge provides tools for C2 operations, tool installation, and
// autonomous red team execution. These tools call the Python C2 operations
// engine and adapters, making them available to the ARTEX worker's LLM agent.
type C2ToolsBridge struct {
	workDir    string
	configDir  string
	configPath string
}

func NewC2ToolsBridge(workDir string) *C2ToolsBridge {
	return &C2ToolsBridge{
		workDir:   workDir,
		configDir: filepath.Join(workDir, "c2", "configs"),
	}
}

// NewC2ToolsBridgeWithConfig binds the bridge to the same c2-config.json the
// server API reads and writes, instead of relying on a guessed work directory.
func NewC2ToolsBridgeWithConfig(workDir, configPath string) *C2ToolsBridge {
	cb := NewC2ToolsBridge(workDir)
	cb.configPath = configPath
	return cb
}

func (cb *C2ToolsBridge) SetConfigPath(configPath string) {
	cb.configPath = configPath
}

// ExtraTools returns C2 and autonomous operation tools for the worker.
func (cb *C2ToolsBridge) ExtraTools() []actool.CoreTool {
	return []actool.CoreTool{
		cb.c2StatusTool(),
		cb.c2SessionsTool(),
		cb.c2ExecuteTool(),
		cb.c2GenerateTool(),
		cb.c2UploadTool(),
		cb.c2DownloadTool(),
		cb.arsenalTool(),
		cb.installToolTool(),
		cb.checkToolsTool(),
		cb.operationPlanTool(),
		cb.executeTechniqueTool(),
	}
}

// callPython invokes a Python helper script and returns JSON output.
func (cb *C2ToolsBridge) callPython(script string, args map[string]any) (map[string]any, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	return cb.callPythonContext(ctx, script, args)
}

// callPythonContext invokes a Python helper script under the given context,
// streaming the args as JSON on stdin and returning the parsed JSON output.
func (cb *C2ToolsBridge) callPythonContext(ctx context.Context, script string, args map[string]any) (map[string]any, error) {
	if args == nil {
		args = map[string]any{}
	}
	payload, _ := json.Marshal(args)
	cmd := exec.CommandContext(ctx, "python3", "-c", script)
	cmd.Stdin = strings.NewReader(string(payload))
	cmd.Dir = cb.workDir
	env := append(os.Environ(), "PYTHONDONTWRITEBYTECODE=1")
	if cb.configPath != "" && strings.TrimSpace(os.Getenv("ARTEX_C2_CONFIG")) == "" {
		env = append(env, "ARTEX_C2_CONFIG="+cb.configPath)
	}
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("python: %v: %s", err, string(out))
	}
	var result map[string]any
	if err := json.Unmarshal(out, &result); err != nil {
		return map[string]any{"raw_output": string(out)}, nil
	}
	return result, nil
}

// ExecuteNative runs a command through a native C2 session, returning the
// real output and exit code from the adapter's execute action.
func (cb *C2ToolsBridge) ExecuteNative(ctx context.Context, c2Name, session, command string) (string, int, error) {
	result, err := cb.callPythonContext(ctx, c2Script("execute", c2Name), map[string]any{
		"session": session,
		"command": command,
	})
	if err != nil {
		return "", -1, err
	}
	if ok, _ := result["ok"].(bool); !ok && len(result) > 0 {
		return "", -1, fmt.Errorf("%v", result["error"])
	}
	inner, _ := result["result"].(map[string]any)
	output := ""
	exitCode := 0
	if inner != nil {
		output, _ = inner["output"].(string)
		if ec, ok := inner["exit_code"].(float64); ok {
			exitCode = int(ec)
		} else if ec, ok := inner["exit_code"].(int); ok {
			exitCode = ec
		}
	}
	return output, exitCode, nil
}

// nativeExecFunc returns an executor bound to this bridge's C2 config that
// runs commands on a native session chosen at call time.
func (cb *C2ToolsBridge) nativeExecFunc() NativeExecutor {
	return func(ctx context.Context, c2Name, session, command string) (string, int, error) {
		return cb.ExecuteNative(ctx, c2Name, session, command)
	}
}

func (cb *C2ToolsBridge) c2StatusTool() actool.CoreTool {
	return actool.Build(actool.Spec{
		Name:        "neuroartex_c2_status",
		Description: "Check C2 framework connectivity. Use to verify your C2 (Cobalt Strike, Havoc, Sliver, Mythic, etc.) is reachable before starting operations.",
		Schema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"c2": map[string]any{"type": "string", "description": "C2 adapter name from config (e.g. havoc, cobaltstrike, sliver)"},
			},
		},
		ReadOnly:   func(_ json.RawMessage) bool { return true },
		Concurrent: func(_ json.RawMessage) bool { return true },
		Run: func(_ context.Context, input json.RawMessage, _ *actool.ToolContext) (actool.Result, error) {
			var args struct {
				C2 string `json:"c2"`
			}
			json.Unmarshal(input, &args)
			result, err := cb.callPython(c2Script("status", args.C2), nil)
			if err != nil {
				return actool.Errorf("C2 status check failed — is the C2 MCP configured? Set ARTEX_C2_CONFIG"), nil
			}
			b, _ := json.MarshalIndent(result, "", "  ")
			return actool.Text(string(b)), nil
		},
	})
}

func (cb *C2ToolsBridge) c2SessionsTool() actool.CoreTool {
	return actool.Build(actool.Spec{
		Name:        "neuroartex_c2_sessions",
		Description: "List active C2 sessions/beacons. Shows all implants calling back to the connected C2 framework.",
		Schema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"c2": map[string]any{"type": "string", "description": "C2 adapter name"},
			},
		},
		ReadOnly:   func(_ json.RawMessage) bool { return true },
		Concurrent: func(_ json.RawMessage) bool { return true },
		Run: func(_ context.Context, input json.RawMessage, _ *actool.ToolContext) (actool.Result, error) {
			var args struct {
				C2 string `json:"c2"`
			}
			json.Unmarshal(input, &args)
			result, err := cb.callPython(c2Script("sessions", args.C2), nil)
			if err != nil {
				return actool.Errorf("C2 not configured"), nil
			}
			b, _ := json.MarshalIndent(result, "", "  ")
			return actool.Text(string(b)), nil
		},
	})
}

func (cb *C2ToolsBridge) c2ExecuteTool() actool.CoreTool {
	return actool.Build(actool.Spec{
		Name:        "neuroartex_c2_execute",
		Description: "Execute a command through a C2 session/beacon. Use for post-exploitation: credential dumping, enumeration, privilege escalation, lateral movement. The command runs on the target through the C2 implant.",
		Schema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"c2":      map[string]any{"type": "string", "description": "C2 adapter name"},
				"session": map[string]any{"type": "string", "description": "Session/beacon ID from c2_sessions"},
				"command": map[string]any{"type": "string", "description": "Command to execute on the target (e.g. whoami, net user, ipconfig)"},
			},
			"required": []string{"session", "command"},
		},
		ReadOnly:   func(_ json.RawMessage) bool { return false },
		Concurrent: func(_ json.RawMessage) bool { return false },
		Run: func(_ context.Context, input json.RawMessage, _ *actool.ToolContext) (actool.Result, error) {
			var args struct {
				C2      string `json:"c2"`
				Session string `json:"session"`
				Command string `json:"command"`
			}
			if err := json.Unmarshal(input, &args); err != nil {
				return actool.Errorf("invalid input"), nil
			}
			result, err := cb.callPython(c2Script("execute", args.C2), map[string]any{
				"session": args.Session, "command": args.Command,
			})
			if err != nil {
				return actool.Errorf("C2 execute failed"), nil
			}
			b, _ := json.MarshalIndent(result, "", "  ")
			return actool.Text(string(b)), nil
		},
	})
}

func (cb *C2ToolsBridge) c2GenerateTool() actool.CoreTool {
	return actool.Build(actool.Spec{
		Name:        "neuroartex_c2_generate",
		Description: "Generate a C2 payload/beacon through the connected C2 framework. The C2 itself generates the implant (Cobalt Strike beacon, Havoc demon, Sliver implant, etc.). Use this after establishing a listener.",
		Schema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"c2":         map[string]any{"type": "string", "description": "C2 adapter name"},
				"protocol":   map[string]any{"type": "string", "description": "Callback protocol: https, http, dns, smb", "default": "https"},
				"host":       map[string]any{"type": "string", "description": "Callback host (your C2 server IP/domain)"},
				"port":       map[string]any{"type": "integer", "description": "Callback port", "default": 443},
				"os":         map[string]any{"type": "string", "description": "Target OS: windows, linux, macos", "default": "windows"},
				"arch":       map[string]any{"type": "string", "description": "Architecture: x64, x86", "default": "x64"},
				"format":     map[string]any{"type": "string", "description": "Output format: exe, dll, ps1, shellcode, raw"},
				"profile_id": map[string]any{"type": "string", "description": "Native C2 beacon profile ID (native adapter only)"},
				"save":       map[string]any{"type": "string", "description": "Path to save the generated payload"},
			},
			"required": []string{"host"},
		},
		ReadOnly:   func(_ json.RawMessage) bool { return false },
		Concurrent: func(_ json.RawMessage) bool { return false },
		Run: func(_ context.Context, input json.RawMessage, _ *actool.ToolContext) (actool.Result, error) {
			var args map[string]any
			json.Unmarshal(input, &args)
			c2Name, _ := args["c2"].(string)
			delete(args, "c2")
			result, err := cb.callPython(c2Script("generate", c2Name), args)
			if err != nil {
				return actool.Errorf("C2 payload generation failed"), nil
			}
			b, _ := json.MarshalIndent(result, "", "  ")
			return actool.Text(string(b)), nil
		},
	})
}

func (cb *C2ToolsBridge) c2UploadTool() actool.CoreTool {
	return actool.Build(actool.Spec{
		Name:        "neuroartex_c2_upload",
		Description: "Upload a file to a target through the C2 session. Use to deploy tools, payloads, or exploits on the compromised host.",
		Schema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"c2":      map[string]any{"type": "string"},
				"session": map[string]any{"type": "string", "description": "C2 session ID"},
				"local":   map[string]any{"type": "string", "description": "Local file path to upload"},
				"remote":  map[string]any{"type": "string", "description": "Remote destination path on target"},
			},
			"required": []string{"session", "local", "remote"},
		},
		ReadOnly:   func(_ json.RawMessage) bool { return false },
		Concurrent: func(_ json.RawMessage) bool { return false },
		Run: func(_ context.Context, input json.RawMessage, _ *actool.ToolContext) (actool.Result, error) {
			var args struct {
				C2      string `json:"c2"`
				Session string `json:"session"`
				Local   string `json:"local"`
				Remote  string `json:"remote"`
			}
			if err := json.Unmarshal(input, &args); err != nil {
				return actool.Errorf("invalid input"), nil
			}
			result, err := cb.callPython(c2Script("upload", args.C2), map[string]any{
				"session": args.Session, "local": args.Local, "remote": args.Remote,
			})
			if err != nil {
				return actool.Errorf("C2 upload failed"), nil
			}
			b, _ := json.MarshalIndent(result, "", "  ")
			return actool.Text(string(b)), nil
		},
	})
}

func (cb *C2ToolsBridge) c2DownloadTool() actool.CoreTool {
	return actool.Build(actool.Spec{
		Name:        "neuroartex_c2_download",
		Description: "Download a file from the target through C2 session. Use to exfiltrate data, grab hashes, or pull evidence.",
		Schema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"c2":      map[string]any{"type": "string"},
				"session": map[string]any{"type": "string"},
				"remote":  map[string]any{"type": "string", "description": "Remote file path on target"},
				"local":   map[string]any{"type": "string", "description": "Local save path"},
			},
			"required": []string{"session", "remote", "local"},
		},
		ReadOnly:   func(_ json.RawMessage) bool { return false },
		Concurrent: func(_ json.RawMessage) bool { return false },
		Run: func(_ context.Context, input json.RawMessage, _ *actool.ToolContext) (actool.Result, error) {
			var args struct {
				C2      string `json:"c2"`
				Session string `json:"session"`
				Remote  string `json:"remote"`
				Local   string `json:"local"`
			}
			if err := json.Unmarshal(input, &args); err != nil {
				return actool.Errorf("invalid input"), nil
			}
			result, err := cb.callPython(c2Script("download", args.C2), map[string]any{
				"session": args.Session, "remote": args.Remote, "local": args.Local,
			})
			if err != nil {
				return actool.Errorf("C2 download failed"), nil
			}
			b, _ := json.MarshalIndent(result, "", "  ")
			return actool.Text(string(b)), nil
		},
	})
}

func (cb *C2ToolsBridge) arsenalDir() string {
	if p := strings.TrimSpace(os.Getenv("ARTEX_ARSENAL_DIR")); p != "" {
		return p
	}
	cfg := strings.TrimSpace(cb.configPath)
	if cfg == "" {
		cfg = strings.TrimSpace(os.Getenv("ARTEX_C2_CONFIG"))
	}
	if cfg == "" {
		cfg = filepath.Join(cb.workDir, "c2", "c2-config.json")
	}
	return filepath.Join(filepath.Dir(cfg), "arsenal")
}

func (cb *C2ToolsBridge) arsenalTool() actool.CoreTool {
	return actool.Build(actool.Spec{
		Name:        "neuroartex_arsenal",
		Description: "List custom payloads, beacons, loaders and tools uploaded to the NeuroArtex Custom Arsenal. Returns artifact metadata and the local blob path, which can be passed to neuroartex_c2_upload to deploy it through a C2 session.",
		Schema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"query": map[string]any{"type": "string", "description": "Optional case-insensitive filter over name, description, type, tags and MITRE IDs"},
			},
		},
		ReadOnly:   func(_ json.RawMessage) bool { return true },
		Concurrent: func(_ json.RawMessage) bool { return true },
		Run: func(_ context.Context, input json.RawMessage, _ *actool.ToolContext) (actool.Result, error) {
			var args struct {
				Query string `json:"query"`
			}
			_ = json.Unmarshal(input, &args)
			dir := cb.arsenalDir()
			data, err := os.ReadFile(filepath.Join(dir, "artifacts.json"))
			if err != nil {
				if os.IsNotExist(err) {
					return actool.Text(`{"artifacts": []}`), nil
				}
				return actool.Errorf("read custom arsenal: " + err.Error()), nil
			}
			var store struct {
				Artifacts []map[string]any `json:"artifacts"`
			}
			if err := json.Unmarshal(data, &store); err != nil {
				return actool.Errorf("parse custom arsenal: " + err.Error()), nil
			}
			q := strings.ToLower(strings.TrimSpace(args.Query))
			out := make([]map[string]any, 0, len(store.Artifacts))
			for _, a := range store.Artifacts {
				if q != "" {
					hay, _ := json.Marshal(a)
					if !strings.Contains(strings.ToLower(string(hay)), q) {
						continue
					}
				}
				if id, _ := a["id"].(string); id != "" {
					blob := filepath.Join(dir, "blobs", id+".bin")
					if _, statErr := os.Stat(blob); statErr == nil {
						a["local_path"] = blob
					}
				}
				out = append(out, a)
			}
			b, _ := json.MarshalIndent(map[string]any{"artifacts": out}, "", "  ")
			return actool.Text(string(b)), nil
		},
	})
}

func (cb *C2ToolsBridge) installToolTool() actool.CoreTool {
	return actool.Build(actool.Spec{
		Name:        "neuroartex_install_tool",
		Description: "Install a pentesting tool at runtime (in the Docker container). Use when you need a tool that isn't available. Supports: nmap, masscan, sqlmap, nuclei, ffuf, gobuster, hydra, john, hashcat, radare2, frida, impacket, crackmapexec, responder, bloodhound, certipy, playwright, adb, apktool, netcat, socat, tcpdump, etc.",
		Schema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"tool":  map[string]any{"type": "string", "description": "Tool name to install"},
				"check": map[string]any{"type": "boolean", "description": "Check if tool is installed instead of installing"},
			},
			"required": []string{"tool"},
		},
		ReadOnly:   func(_ json.RawMessage) bool { return false },
		Concurrent: func(_ json.RawMessage) bool { return false },
		Run: func(_ context.Context, input json.RawMessage, _ *actool.ToolContext) (actool.Result, error) {
			var args struct {
				Tool  string `json:"tool"`
				Check bool   `json:"check"`
			}
			if err := json.Unmarshal(input, &args); err != nil {
				return actool.Errorf("invalid input"), nil
			}
			action := "install_tool"
			if args.Check {
				action = "check_tool"
			}
			script := fmt.Sprintf(`
import sys, json
sys.path.insert(0, '.')
from c2.operations.engine import C2OperationsEngine
e = C2OperationsEngine()
args = json.loads(sys.stdin.read())
if '%s' == 'check_tool':
    r = e.check_tools([args['tool']])
else:
    r = e.install_tool(args['tool'])
print(json.dumps(r))
`, action)
			result, err := cb.callPython(script, map[string]any{"tool": args.Tool})
			if err != nil {
				return actool.Errorf("install failed"), nil
			}
			b, _ := json.MarshalIndent(result, "", "  ")
			return actool.Text(string(b)), nil
		},
	})
}

func (cb *C2ToolsBridge) checkToolsTool() actool.CoreTool {
	return actool.Build(actool.Spec{
		Name:        "neuroartex_check_tools",
		Description: "Check which pentesting tools are available in this environment. Returns installed and missing tools. Use at the start of an engagement to know what you have.",
		Schema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"tools": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Specific tools to check (empty = check all common pentest tools)"},
			},
		},
		ReadOnly:   func(_ json.RawMessage) bool { return true },
		Concurrent: func(_ json.RawMessage) bool { return true },
		Run: func(_ context.Context, input json.RawMessage, _ *actool.ToolContext) (actool.Result, error) {
			var args struct {
				Tools []string `json:"tools"`
			}
			json.Unmarshal(input, &args)
			script := `
import sys, json
sys.path.insert(0, '.')
from c2.operations.engine import C2OperationsEngine
e = C2OperationsEngine()
args = json.loads(sys.stdin.read())
tools = args.get('tools') or None
print(json.dumps(e.check_tools(tools)))
`
			result, err := cb.callPython(script, map[string]any{"tools": args.Tools})
			if err != nil {
				return actool.Errorf("check failed"), nil
			}
			b, _ := json.MarshalIndent(result, "", "  ")
			return actool.Text(string(b)), nil
		},
	})
}

func (cb *C2ToolsBridge) operationPlanTool() actool.CoreTool {
	return actool.Build(actool.Spec{
		Name:        "neuroartex_operation_plan",
		Description: "Generate a full autonomous red team operation plan with phases (initial access → C2 → discovery → credential access → lateral movement → privesc → objectives). The plan maps workers, tools, and techniques to each phase.",
		Schema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"target":     map[string]any{"type": "string", "description": "Primary target (IP, domain, or network range)"},
				"scope":      map[string]any{"type": "object", "description": "Engagement scope (in_scope hosts/domains, out_of_scope)"},
				"objectives": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Engagement objectives (e.g. credential_access, domain_admin, data_exfiltration)"},
			},
			"required": []string{"target"},
		},
		ReadOnly:   func(_ json.RawMessage) bool { return true },
		Concurrent: func(_ json.RawMessage) bool { return true },
		Run: func(_ context.Context, input json.RawMessage, _ *actool.ToolContext) (actool.Result, error) {
			var args map[string]any
			json.Unmarshal(input, &args)
			script := `
import sys, json
sys.path.insert(0, '.')
from c2.operations.engine import C2OperationsEngine
e = C2OperationsEngine()
args = json.loads(sys.stdin.read())
print(json.dumps(e.plan_operation(
    target=args.get('target', ''),
    scope=args.get('scope', {}),
    objectives=args.get('objectives')
)))
`
			result, err := cb.callPython(script, args)
			if err != nil {
				return actool.Errorf("operation planning failed"), nil
			}
			b, _ := json.MarshalIndent(result, "", "  ")
			return actool.Text(string(b)), nil
		},
	})
}

func (cb *C2ToolsBridge) executeTechniqueTool() actool.CoreTool {
	return actool.Build(actool.Spec{
		Name:        "neuroartex_execute_technique",
		Description: "Execute a MITRE ATT&CK technique through a C2 session. Supports: T1003 (credential dump), T1003.001 (LSASS), T1003.006 (DCSync), T1053.005 (scheduled task), T1548.002 (UAC bypass), T1055 (process injection), T1558.003 (Kerberoasting), T1558.004 (AS-REP roasting), T1021.002 (SMB lateral), T1134 (token manipulation), and 15+ more.",
		Schema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"c2":        map[string]any{"type": "string", "description": "C2 adapter name"},
				"session":   map[string]any{"type": "string", "description": "C2 session ID"},
				"technique": map[string]any{"type": "string", "description": "MITRE ATT&CK technique ID (e.g. T1003.001) or name (e.g. kerberoast)"},
				"params":    map[string]any{"type": "object", "description": "Technique-specific parameters"},
			},
			"required": []string{"session", "technique"},
		},
		ReadOnly:   func(_ json.RawMessage) bool { return false },
		Concurrent: func(_ json.RawMessage) bool { return false },
		Run: func(_ context.Context, input json.RawMessage, _ *actool.ToolContext) (actool.Result, error) {
			var args struct {
				C2        string         `json:"c2"`
				Session   string         `json:"session"`
				Technique string         `json:"technique"`
				Params    map[string]any `json:"params"`
			}
			if err := json.Unmarshal(input, &args); err != nil {
				return actool.Errorf("invalid input"), nil
			}
			script := `
import sys, json
sys.path.insert(0, '.')
from c2.operations.engine import C2OperationsEngine
e = C2OperationsEngine()
args = json.loads(sys.stdin.read())
print(json.dumps(e.execute_technique(
    session_id=args['session'],
    technique=args['technique'],
    params=args.get('params'),
    c2_name=args.get('c2')
)))
`
			result, err := cb.callPython(script, map[string]any{
				"c2": args.C2, "session": args.Session, "technique": args.Technique, "params": args.Params,
			})
			if err != nil {
				return actool.Errorf("technique execution failed"), nil
			}
			b, _ := json.MarshalIndent(result, "", "  ")
			return actool.Text(string(b)), nil
		},
	})
}

// c2Script generates Python code that calls the C2 adapter directly.
func c2Script(action, c2Name string) string {
	return fmt.Sprintf(`
import sys, json, os, pathlib
sys.path.insert(0, '.')
from c2.c2_adapter import load_adapters
from adapters.base import C2Error
os.chdir(str(pathlib.Path(__file__).resolve().parent) if '__file__' in dir() else '.')
config_path = os.environ.get('ARTEX_C2_CONFIG', 'c2/c2-config.json')
try:
    adapters, default_name = load_adapters(config_path)
except Exception as e:
    print(json.dumps({"ok": False, "error": f"C2 config not found at {config_path}: {e}"}))
    sys.exit(0)
c2_name = %q or default_name
if c2_name not in adapters:
    print(json.dumps({"ok": False, "error": f"C2 '{c2_name}' not found. Available: {list(adapters.keys())}"}))
    sys.exit(0)
adapter = adapters[c2_name]
args = json.loads(sys.stdin.read()) if not sys.stdin.isatty() else {}
try:
    result = adapter.perform(%q, **{k:v for k,v in args.items() if k != 'c2'})
    print(json.dumps(result))
except C2Error as e:
    print(json.dumps({"ok": False, "error": str(e)}))
except Exception as e:
    print(json.dumps({"ok": False, "error": str(e)}))
`, c2Name, action)
}
