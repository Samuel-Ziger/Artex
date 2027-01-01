package integration

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	actool "github.com/Autumn-27/norma/tool"
)

func TestC2BridgeNativeToolsUseRealAdapter(t *testing.T) {
	dir := t.TempDir()
	stateDir := filepath.Join(dir, "native")
	if err := os.MkdirAll(stateDir, 0700); err != nil {
		t.Fatal(err)
	}
	state := map[string]any{
		"profiles": map[string]any{
			"p_1": map[string]any{
				"id": "p_1", "name": "default", "protocol": "http", "host": "127.0.0.1",
				"port": 8787, "beacon_key": "bk_bridge_test", "sleep": 2, "jitter": 5,
			},
		},
		"sessions": map[string]any{
			"s_1": map[string]any{
				"id": "s_1", "profile_id": "p_1", "status": "active", "hostname": "victim",
				"username": "alice", "os": "linux", "arch": "x64",
			},
		},
		"tasks": map[string]any{},
	}
	stateRaw, _ := json.Marshal(state)
	if err := os.WriteFile(filepath.Join(stateDir, "state.json"), stateRaw, 0600); err != nil {
		t.Fatal(err)
	}
	arsenalDir := filepath.Join(dir, "arsenal")
	if err := os.MkdirAll(filepath.Join(arsenalDir, "blobs"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(arsenalDir, "blobs", "a_1.bin"), []byte("payload"), 0600); err != nil {
		t.Fatal(err)
	}
	arsenalMeta := `{"artifacts":[{"id":"a_1","name":"custom-beacon","type":"implant","platform":"linux","filename":"beacon.bin","sha256":"abc","size":7,"source":"upload","created_at":1}]}`
	if err := os.WriteFile(filepath.Join(arsenalDir, "artifacts.json"), []byte(arsenalMeta), 0600); err != nil {
		t.Fatal(err)
	}
	cfgPath := filepath.Join(dir, "c2-config.json")
	cfg := `{"default":"native","adapters":{"native":{"kind":"native","enabled":true,"state_dir":` + jsonString(stateDir) + `,"audit_log":` + jsonString(filepath.Join(dir, "audit.jsonl")) + `}}}`
	if err := os.WriteFile(cfgPath, []byte(cfg), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ARTEX_C2_CONFIG", "")
	t.Setenv("ARTEX_ARSENAL_DIR", "")
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	cb := NewC2ToolsBridgeWithConfig(root, cfgPath)
	tools := map[string]actool.CoreTool{}
	for _, tool := range cb.ExtraTools() {
		tools[tool.Name()] = tool
	}

	statusTool := tools["neuroartex_c2_status"]
	statusInput, _ := json.Marshal(map[string]string{"c2": "native"})
	statusResult, err := statusTool.Call(context.Background(), statusInput, &actool.ToolContext{})
	if err != nil {
		t.Fatal(err)
	}
	statusText := statusResult.Flatten()
	if !strings.Contains(statusText, `"sessions_active": 1`) || !strings.Contains(statusText, `"profiles": 1`) {
		t.Fatalf("unexpected status output: %s", statusText)
	}

	genTool := tools["neuroartex_c2_generate"]
	genInput, _ := json.Marshal(map[string]any{
		"c2": "native", "profile_id": "p_1", "protocol": "http", "host": "127.0.0.1", "port": 8787,
		"os": "linux", "arch": "amd64",
	})
	genResult, err := genTool.Call(context.Background(), genInput, &actool.ToolContext{})
	if err != nil {
		t.Fatal(err)
	}
	genText := genResult.Flatten()
	if !strings.Contains(genText, "artex_beacon.py") || !strings.Contains(genText, "/api/neuroartex/beacon") {
		t.Fatalf("unexpected generate output: %.500s", genText)
	}

	arsenalTool := tools["neuroartex_arsenal"]
	arsenalResult, err := arsenalTool.Call(context.Background(), json.RawMessage(`{}`), &actool.ToolContext{})
	if err != nil {
		t.Fatal(err)
	}
	arsenalText := arsenalResult.Flatten()
	if !strings.Contains(arsenalText, "custom-beacon") || !strings.Contains(arsenalText, "local_path") {
		t.Fatalf("unexpected arsenal output: %s", arsenalText)
	}
}

func jsonString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func TestC2BridgeExecuteNativeWaitsForBeaconResult(t *testing.T) {
	dir := t.TempDir()
	stateDir := filepath.Join(dir, "native")
	if err := os.MkdirAll(filepath.Join(stateDir, "tasks"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(stateDir, "results"), 0700); err != nil {
		t.Fatal(err)
	}
	state := map[string]any{
		"profiles": map[string]any{
			"p_1": map[string]any{"id": "p_1", "name": "default", "protocol": "http", "host": "127.0.0.1", "port": 8787, "beacon_key": "bk", "sleep": 1, "jitter": 0},
		},
		"sessions": map[string]any{
			"s_1": map[string]any{"id": "s_1", "profile_id": "p_1", "status": "active", "hostname": "tgt"},
		},
		"tasks": map[string]any{},
	}
	stateRaw, _ := json.Marshal(state)
	if err := os.WriteFile(filepath.Join(stateDir, "state.json"), stateRaw, 0600); err != nil {
		t.Fatal(err)
	}
	cfgPath := filepath.Join(dir, "c2-config.json")
	cfg := `{"default":"native","adapters":{"native":{"kind":"native","enabled":true,"state_dir":` + jsonString(stateDir) + `,"audit_log":` + jsonString(filepath.Join(dir, "audit.jsonl")) + `,"timeout_seconds":30}}}`
	if err := os.WriteFile(cfgPath, []byte(cfg), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ARTEX_C2_CONFIG", "")
	t.Setenv("ARTEX_ARSENAL_DIR", "")
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	cb := NewC2ToolsBridgeWithConfig(root, cfgPath)

	type result struct {
		out  string
		code int
		err  error
	}
	done := make(chan result, 1)
	go func() {
		out, code, err := cb.ExecuteNative(context.Background(), "native", "s_1", "whoami")
		done <- result{out, code, err}
	}()

	// Wait for the adapter to enqueue a task, then answer it as a beacon result.
	var taskID string
	deadline := time.Now().Add(10 * time.Second)
	for taskID == "" && time.Now().Before(deadline) {
		entries, err := os.ReadDir(filepath.Join(stateDir, "tasks"))
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			name := entry.Name()
			if len(name) < 5 || name[0] == '.' {
				continue
			}
			taskID = strings.TrimSuffix(name, ".json")
			break
		}
		if taskID == "" {
			time.Sleep(20 * time.Millisecond)
		}
	}
	if taskID == "" {
		t.Fatal("task was never enqueued by the native adapter")
	}

	res, _ := json.Marshal(map[string]any{"ok": true, "output": "uid=0(root) gid=0(root)", "exit_code": 0})
	if err := os.WriteFile(filepath.Join(stateDir, "results", taskID+".json"), res, 0600); err != nil {
		t.Fatal(err)
	}

	select {
	case r := <-done:
		if r.err != nil {
			t.Fatalf("ExecuteNative error: %v", r.err)
		}
		if !strings.Contains(r.out, "uid=0(root)") {
			t.Fatalf("unexpected output %q", r.out)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("ExecuteNative did not return after the result was written")
	}
}
