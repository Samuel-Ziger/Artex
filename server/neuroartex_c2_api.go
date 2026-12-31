package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// c2ConfigEntry represents one C2 framework in c2-config.json. The canonical
// on-disk format is the one consumed by c2/c2_adapter.py: an "adapters" object
// keyed by name with kind/base_url fields. The web API keeps a flat entry shape
// and loadC2Config also accepts the legacy list form and top-level mappings.
type c2ConfigEntry struct {
	Name           string         `json:"name"`
	Framework      string         `json:"framework"`
	URL            string         `json:"url,omitempty"`
	Token          string         `json:"token,omitempty"`
	TokenEnv       string         `json:"token_env,omitempty"`
	Enabled        *bool          `json:"enabled,omitempty"`
	TimeoutSeconds int            `json:"timeout_seconds,omitempty"`
	Mode           string         `json:"mode,omitempty"`
	VerifyTLS      *bool          `json:"verify_tls,omitempty"`
	ClientBin      string         `json:"client_bin,omitempty"`
	ConfigPath     string         `json:"config_path,omitempty"`
	Options        map[string]any `json:"options,omitempty"`
}

func c2EntryEnabled(e c2ConfigEntry) bool {
	return e.Enabled == nil || *e.Enabled
}

// c2ConfigFile represents the parsed c2-config.json structure.
type c2ConfigFile struct {
	Default  string          `json:"default"`
	Adapters []c2ConfigEntry `json:"adapters"`
}

func (s *Server) c2ConfigPath() string {
	if p := strings.TrimSpace(os.Getenv("ARTEX_C2_CONFIG")); p != "" {
		return p
	}
	return filepath.Join(s.m.dir, "c2", "c2-config.json")
}

func parseC2Entry(name string, raw map[string]any) c2ConfigEntry {
	entry := c2ConfigEntry{Name: name}
	str := func(keys ...string) string {
		for _, k := range keys {
			if v, ok := raw[k]; ok {
				if s, ok := v.(string); ok && s != "" {
					return s
				}
			}
		}
		return ""
	}
	entry.Framework = str("framework", "kind")
	if entry.Framework == "" {
		entry.Framework = name
	}
	entry.URL = str("url", "base_url")
	entry.Token = str("token")
	entry.TokenEnv = str("token_env")
	entry.Mode = str("mode")
	entry.ClientBin = str("client_bin")
	entry.ConfigPath = str("config_path")
	if p := str("config_flag", "rc_flag"); p != "" {
		if entry.Options == nil {
			entry.Options = map[string]any{}
		}
		if str("config_flag") != "" {
			entry.Options["config_flag"] = str("config_flag")
		}
		if str("rc_flag") != "" {
			entry.Options["rc_flag"] = str("rc_flag")
		}
	}
	if v, ok := raw["enabled"].(bool); ok {
		entry.Enabled = &v
	}
	if v, ok := raw["timeout_seconds"].(float64); ok && v > 0 {
		entry.TimeoutSeconds = int(v)
	}
	if v, ok := raw["verify_tls"].(bool); ok {
		entry.VerifyTLS = &v
	}
	known := map[string]bool{
		"name": true, "id": true, "framework": true, "kind": true, "url": true,
		"base_url": true, "token": true, "token_env": true, "enabled": true,
		"timeout_seconds": true, "mode": true, "verify_tls": true,
		"client_bin": true, "config_path": true, "config_flag": true,
		"rc_flag": true, "options": true,
	}
	if opts, ok := raw["options"].(map[string]any); ok {
		if entry.Options == nil {
			entry.Options = map[string]any{}
		}
		for k, v := range opts {
			entry.Options[k] = v
		}
	}
	for k, v := range raw {
		if known[k] {
			continue
		}
		if entry.Options == nil {
			entry.Options = map[string]any{}
		}
		entry.Options[k] = v
	}
	return entry
}

// decodeC2Config accepts the canonical adapters object, the legacy adapters
// array written by older builds, and a top-level per-framework mapping.
func decodeC2Config(data []byte) (*c2ConfigFile, error) {
	var root map[string]json.RawMessage
	if err := json.Unmarshal(data, &root); err != nil {
		return nil, err
	}
	cfg := &c2ConfigFile{Adapters: []c2ConfigEntry{}}
	if raw, ok := root["default"]; ok {
		_ = json.Unmarshal(raw, &cfg.Default)
	}
	addRaw := func(name string, raw json.RawMessage) error {
		var obj map[string]any
		if err := json.Unmarshal(raw, &obj); err != nil {
			return err
		}
		cfg.Adapters = append(cfg.Adapters, parseC2Entry(name, obj))
		return nil
	}
	if rawAdapters, ok := root["adapters"]; ok {
		trimmed := bytes.TrimSpace(rawAdapters)
		if len(trimmed) > 0 && trimmed[0] == '[' {
			var items []map[string]any
			if err := json.Unmarshal(trimmed, &items); err != nil {
				return nil, err
			}
			for _, item := range items {
				name, _ := item["name"].(string)
				if name == "" {
					name, _ = item["id"].(string)
				}
				if name == "" {
					continue
				}
				cfg.Adapters = append(cfg.Adapters, parseC2Entry(name, item))
			}
			return cfg, nil
		}
		if len(trimmed) > 0 && trimmed[0] == '{' {
			var items map[string]json.RawMessage
			if err := json.Unmarshal(trimmed, &items); err != nil {
				return nil, err
			}
			for name, raw := range items {
				if err := addRaw(name, raw); err != nil {
					return nil, err
				}
			}
		}
		return cfg, nil
	}
	// Top-level mapping format used by c2/c2-config.example.json.
	for name, raw := range root {
		if strings.HasPrefix(name, "_") || name == "default" {
			continue
		}
		if err := addRaw(name, raw); err != nil {
			continue
		}
	}
	return cfg, nil
}

func (s *Server) loadC2Config() (*c2ConfigFile, error) {
	data, err := os.ReadFile(s.c2ConfigPath())
	if err != nil {
		if os.IsNotExist(err) {
			return &c2ConfigFile{Adapters: []c2ConfigEntry{}}, nil
		}
		return nil, err
	}
	return decodeC2Config(data)
}

func (s *Server) saveC2Config(cfg *c2ConfigFile) error {
	path := s.c2ConfigPath()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	adapters := make(map[string]any, len(cfg.Adapters))
	for _, a := range cfg.Adapters {
		item := map[string]any{}
		for k, v := range a.Options {
			item[k] = v
		}
		item["kind"] = a.Framework
		if a.URL != "" {
			item["base_url"] = a.URL
		}
		if a.Token != "" {
			item["token"] = a.Token
		}
		if a.TokenEnv != "" {
			item["token_env"] = a.TokenEnv
		}
		if a.TimeoutSeconds > 0 {
			item["timeout_seconds"] = a.TimeoutSeconds
		}
		if a.Mode != "" {
			item["mode"] = a.Mode
		}
		if a.VerifyTLS != nil {
			item["verify_tls"] = *a.VerifyTLS
		}
		if a.ClientBin != "" {
			item["client_bin"] = a.ClientBin
		}
		if a.ConfigPath != "" {
			item["config_path"] = a.ConfigPath
		}
		item["enabled"] = c2EntryEnabled(a)
		adapters[a.Name] = item
	}
	out := map[string]any{"adapters": adapters}
	if cfg.Default != "" {
		out["default"] = cfg.Default
	}
	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0600)
}

// nxListC2 returns the C2 configuration (tokens masked).
func (s *Server) nxListC2(w http.ResponseWriter, r *http.Request) {
	cfg, err := s.loadC2Config()
	if err != nil {
		writeJSON(w, 500, map[string]any{"error": err.Error()})
		return
	}
	masked := make([]map[string]any, len(cfg.Adapters))
	for i, a := range cfg.Adapters {
		tok := ""
		if a.Token != "" {
			tok = a.Token[:min(4, len(a.Token))] + "****"
		}
		masked[i] = map[string]any{
			"name":      a.Name,
			"framework": a.Framework,
			"url":       a.URL,
			"token":     tok,
			"enabled":   c2EntryEnabled(a),
		}
	}
	writeJSON(w, 200, map[string]any{"default": cfg.Default, "adapters": masked})
}

// nxSaveC2 adds or updates a C2 adapter in the config.
func (s *Server) nxSaveC2(w http.ResponseWriter, r *http.Request) {
	var entry c2ConfigEntry
	if err := json.NewDecoder(r.Body).Decode(&entry); err != nil {
		writeJSON(w, 400, map[string]any{"error": "invalid JSON"})
		return
	}
	if entry.Enabled == nil {
		entry.Enabled = new(bool)
		*entry.Enabled = true
	}
	if entry.Name == "" || entry.Framework == "" {
		writeJSON(w, 400, map[string]any{"error": "name and framework are required"})
		return
	}
	if entry.URL == "" && strings.ToLower(entry.Framework) != "sliver" && entry.Options["base_url"] == nil {
		writeJSON(w, 400, map[string]any{"error": "url is required for this framework"})
		return
	}
	cfg, err := s.loadC2Config()
	if err != nil {
		writeJSON(w, 500, map[string]any{"error": err.Error()})
		return
	}
	found := false
	for i, a := range cfg.Adapters {
		if a.Name == entry.Name {
			cfg.Adapters[i] = entry
			found = true
			break
		}
	}
	if !found {
		cfg.Adapters = append(cfg.Adapters, entry)
	}
	if cfg.Default == "" {
		cfg.Default = entry.Name
	}
	if err := s.saveC2Config(cfg); err != nil {
		writeJSON(w, 500, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

// nxDeleteC2 removes a C2 adapter from the config.
func (s *Server) nxDeleteC2(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	cfg, err := s.loadC2Config()
	if err != nil {
		writeJSON(w, 500, map[string]any{"error": err.Error()})
		return
	}
	newAdapters := make([]c2ConfigEntry, 0, len(cfg.Adapters))
	for _, a := range cfg.Adapters {
		if a.Name != name {
			newAdapters = append(newAdapters, a)
		}
	}
	cfg.Adapters = newAdapters
	if cfg.Default == name && len(cfg.Adapters) > 0 {
		cfg.Default = cfg.Adapters[0].Name
	}
	if err := s.saveC2Config(cfg); err != nil {
		writeJSON(w, 500, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

// nxTestC2 tests connectivity to a C2 adapter by calling its status() method.
func (s *Server) nxTestC2(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	script := fmt.Sprintf(`
import sys, json, os
sys.path.insert(0, %q)
os.chdir(%q)
from c2.c2_adapter import load_adapters
try:
    adapters, _ = load_adapters(%q)
except Exception as e:
    print(json.dumps({"ok": False, "error": str(e)}))
    sys.exit(0)
if %q not in adapters:
    print(json.dumps({"ok": False, "error": "adapter not found"}))
    sys.exit(0)
try:
    result = adapters[%q].status()
    print(json.dumps({"ok": True, "status": result}))
except Exception as e:
    print(json.dumps({"ok": False, "error": str(e)}))
`, s.m.dir, s.m.dir, s.c2ConfigPath(), name, name)

	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "python3", "-c", script)
	cmd.Dir = s.m.dir
	out, err := cmd.Output()
	if err != nil {
		writeJSON(w, 200, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	var result map[string]any
	if err := json.Unmarshal(out, &result); err != nil {
		writeJSON(w, 200, map[string]any{"ok": false, "error": "invalid output"})
		return
	}
	writeJSON(w, 200, result)
}

// nxC2Sessions lists active sessions/beacons from a C2 adapter.
func (s *Server) nxC2Sessions(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	script := fmt.Sprintf(`
import sys, json, os
sys.path.insert(0, %q)
os.chdir(%q)
from c2.c2_adapter import load_adapters
try:
    adapters, _ = load_adapters(%q)
except Exception as e:
    print(json.dumps({"ok": False, "error": str(e)}))
    sys.exit(0)
if %q not in adapters:
    print(json.dumps({"ok": False, "error": "adapter not found"}))
    sys.exit(0)
try:
    sessions = adapters[%q].sessions()
    print(json.dumps({"ok": True, "sessions": sessions}))
except Exception as e:
    print(json.dumps({"ok": False, "error": str(e)}))
`, s.m.dir, s.m.dir, s.c2ConfigPath(), name, name)

	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "python3", "-c", script)
	cmd.Dir = s.m.dir
	out, err := cmd.Output()
	if err != nil {
		writeJSON(w, 200, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	var result map[string]any
	if err := json.Unmarshal(out, &result); err != nil {
		writeJSON(w, 200, map[string]any{"ok": false, "error": "invalid output"})
		return
	}
	writeJSON(w, 200, result)
}

// nxNeuroArtexSettings returns NeuroArtex-specific settings.
func (s *Server) nxNeuroArtexSettings(w http.ResponseWriter, r *http.Request) {
	autoVote, _, _ := s.m.pg.GetSetting("neuroartex_auto_vote")
	c2Cfg, _ := s.loadC2Config()
	c2Count := 0
	if c2Cfg != nil {
		c2Count = len(c2Cfg.Adapters)
	}

	writeJSON(w, 200, map[string]any{
		"auto_vote":  autoVote == "true",
		"c2_count":   c2Count,
		"c2_default": c2Cfg.Default,
		"shield":     true,
		"stealth":    true,
		"edr_check":  true,
	})
}
