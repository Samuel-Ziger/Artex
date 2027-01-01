package integration

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/BaaRai/NeuroArtex/adpath"
	"github.com/BaaRai/NeuroArtex/cloudattack"

	actool "github.com/Autumn-27/norma/tool"
)

func findBridgeTool(t *testing.T, tb *ToolsBridge, name string) actool.CoreTool {
	t.Helper()
	for _, tool := range tb.ExtraTools() {
		if tool.Name() == name {
			return tool
		}
	}
	t.Fatalf("tool %s not found", name)
	return nil
}

func TestCloudChainToolExecutesViaNativeExecutor(t *testing.T) {
	tb := testBridge(t)
	tb.offensive.Cloud = cloudattack.NewCloudEngine()
	var got []string
	tb.offensive.Native = func(_ context.Context, c2, session, command string) (string, int, error) {
		got = append(got, c2+"/"+session+"/"+command)
		return "done: " + command, 0, nil
	}

	tool := findBridgeTool(t, tb, "neuroartex_cloud_chain")
	input, _ := json.Marshal(map[string]any{
		"c2": "native", "session": "s1", "provider": "aws",
		"perms": []string{"iam:AttachUserPolicy"},
	})
	res, err := tool.Call(context.Background(), input, &actool.ToolContext{})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0] != "native/s1/aws iam attach-user-policy --user-name <user> --policy-arn arn:aws:iam::aws:policy/AdministratorAccess" {
		t.Fatalf("unexpected native commands: %v", got)
	}
	text := res.Flatten()
	if !strings.Contains(text, `"ok": true`) || !strings.Contains(text, "done: aws iam attach-user-policy") {
		t.Fatalf("unexpected tool output: %s", text)
	}
}

func TestADPathToolExecutesViaNativeExecutor(t *testing.T) {
	tb := testBridge(t)
	tb.offensive.ADPath = adpath.New()
	bh := `{"users":[{"name":"alice","objectid":"U1"}],"groups":[{"name":"Domain Admins","objectid":"G1"}],"relationships":[{"source":"U1","target":"G1","type":"MemberOf"}]}`
	if err := tb.offensive.ADPath.IngestBloodHound([]byte(bh)); err != nil {
		t.Fatal(err)
	}
	var got []string
	tb.offensive.Native = func(_ context.Context, c2, session, command string) (string, int, error) {
		got = append(got, c2+"/"+session+"/"+command)
		return "ok: " + command, 0, nil
	}

	tool := findBridgeTool(t, tb, "neuroartex_ad_path")
	input, _ := json.Marshal(map[string]any{
		"c2": "native", "session": "s1", "source": "U1", "target": "G1",
		"domain": "corp.local", "username": "alice", "password": "pw",
	})
	res, err := tool.Call(context.Background(), input, &actool.ToolContext{})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || !strings.Contains(got[0], "dacledit.py") {
		t.Fatalf("unexpected native commands: %v", got)
	}
	text := res.Flatten()
	if !strings.Contains(text, `"ok": true`) || !strings.Contains(text, "ok: dacledit.py") {
		t.Fatalf("unexpected tool output: %s", text)
	}
}

func TestADPathToolRequiresNativeSession(t *testing.T) {
	tb := testBridge(t)
	tb.offensive.ADPath = adpath.New()
	tb.offensive.Native = nil
	tool := findBridgeTool(t, tb, "neuroartex_ad_path")
	input, _ := json.Marshal(map[string]any{"session": "s1", "source": "U1", "target": "G1"})
	res, err := tool.Call(context.Background(), input, &actool.ToolContext{})
	if err != nil {
		t.Fatal(err)
	}
	text := res.Flatten()
	if !strings.Contains(text, `"ok": false`) || !strings.Contains(text, "native C2 session not configured") {
		t.Fatalf("unexpected tool output: %s", text)
	}
}
