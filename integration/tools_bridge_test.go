package integration

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/BaaRai/NeuroArtex/credint"
	"github.com/BaaRai/NeuroArtex/evasion"
	"github.com/BaaRai/NeuroArtex/lolbins"
	"github.com/BaaRai/NeuroArtex/shield"
	"github.com/BaaRai/NeuroArtex/stealth"

	actool "github.com/Autumn-27/norma/tool"
)

func testBridge(t *testing.T) *ToolsBridge {
	t.Helper()
	oc := &OffensiveCapabilities{
		EDR:     evasion.NewEDREngine(),
		LOLBins: lolbins.NewCatalog(),
		CredInt: credint.New(),
	}
	ec := NewEnhancedCapabilities(
		shield.ShieldConfig{Enabled: true, ScanEncoded: true},
		stealth.StealthConfig{Enabled: true, ProxyRotation: true, TLSImpersonation: true},
	)
	ec.SkillsDir = "testdata"
	tb := NewToolsBridge(oc, ec, "testdata")
	tb.EnableAll()
	return tb
}

func TestExtraToolsCount(t *testing.T) {
	tb := testBridge(t)
	tools := tb.ExtraTools()
	if len(tools) != 24 {
		t.Fatalf("expected 24 tools (13 capability + 11 C2), got %d", len(tools))
	}
}

func TestExtraToolsDisabled(t *testing.T) {
	tb := testBridge(t)
	tb.SetEnabled("shield_scan", false)
	tools := tb.ExtraTools()
	if len(tools) != 23 {
		t.Fatalf("expected 23 tools after disabling shield_scan, got %d", len(tools))
	}
}

func TestC2ToolsDisabled(t *testing.T) {
	tb := testBridge(t)
	tb.SetEnabled("c2_ops", false)
	tools := tb.ExtraTools()
	if len(tools) != 13 {
		t.Fatalf("expected 13 tools after disabling c2_ops, got %d", len(tools))
	}
}

func TestToolNames(t *testing.T) {
	tb := testBridge(t)
	tools := tb.ExtraTools()
	names := make(map[string]bool)
	for _, tool := range tools {
		names[tool.Name()] = true
	}
	expected := []string{
		"neuroartex_shield_scan", "neuroartex_stealth_request",
		"neuroartex_evasive_payloads",
		"neuroartex_edr_check", "neuroartex_oob_listener",
		"neuroartex_adversary_profile", "neuroartex_ics_skill",
		"neuroartex_lolbin_lookup", "neuroartex_credential_correlate",
		"neuroartex_ad_path", "neuroartex_cloud_chain",
		"neuroartex_c2_status", "neuroartex_c2_sessions",
		"neuroartex_c2_execute", "neuroartex_c2_generate",
		"neuroartex_c2_upload", "neuroartex_c2_download",
		"neuroartex_arsenal",
		"neuroartex_install_tool", "neuroartex_check_tools",
		"neuroartex_operation_plan", "neuroartex_execute_technique",
	}
	for _, name := range expected {
		if !names[name] {
			t.Errorf("missing tool: %s", name)
		}
	}
}

func TestShieldScanTool(t *testing.T) {
	tb := testBridge(t)
	tools := tb.ExtraTools()
	var shieldTool actool.CoreTool
	for _, tool := range tools {
		if tool.Name() == "neuroartex_shield_scan" {
			shieldTool = tool
			break
		}
	}
	if shieldTool == nil {
		t.Fatal("shield_scan tool not found")
	}
	input, _ := json.Marshal(map[string]string{"content": "Hello world", "source": "test"})
	result, err := shieldTool.Call(context.Background(), input, &actool.ToolContext{})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Content) == 0 {
		t.Fatal("empty result")
	}
}

func TestEvasivePayloadsTool(t *testing.T) {
	tb := testBridge(t)
	tools := tb.ExtraTools()
	var payloadTool actool.CoreTool
	for _, tool := range tools {
		if tool.Name() == "neuroartex_evasive_payloads" {
			payloadTool = tool
			break
		}
	}
	if payloadTool == nil {
		t.Fatal("evasive_payloads tool not found")
	}
	input, _ := json.Marshal(map[string]string{"vuln_type": "xss", "context": "tag"})
	result, err := payloadTool.Call(context.Background(), input, &actool.ToolContext{})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Content) == 0 {
		t.Fatal("empty result")
	}
}

func TestEDRCheckTool(t *testing.T) {
	tb := testBridge(t)
	tools := tb.ExtraTools()
	var edrTool actool.CoreTool
	for _, tool := range tools {
		if tool.Name() == "neuroartex_edr_check" {
			edrTool = tool
			break
		}
	}
	if edrTool == nil {
		t.Fatal("edr_check tool not found")
	}
	input, _ := json.Marshal(map[string]string{"technique": "mimikatz", "edr_name": "crowdstrike"})
	result, err := edrTool.Call(context.Background(), input, &actool.ToolContext{})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Content) == 0 {
		t.Fatal("empty result")
	}
}

func TestLolbinLookupTool(t *testing.T) {
	tb := testBridge(t)
	tools := tb.ExtraTools()
	var lolTool actool.CoreTool
	for _, tool := range tools {
		if tool.Name() == "neuroartex_lolbin_lookup" {
			lolTool = tool
			break
		}
	}
	if lolTool == nil {
		t.Fatal("lolbin_lookup tool not found")
	}
	input, _ := json.Marshal(map[string]string{"os": "windows"})
	result, err := lolTool.Call(context.Background(), input, &actool.ToolContext{})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Content) == 0 {
		t.Fatal("empty result")
	}
}

func TestCredentialCorrelateTool(t *testing.T) {
	tb := testBridge(t)
	tools := tb.ExtraTools()
	var credTool actool.CoreTool
	for _, tool := range tools {
		if tool.Name() == "neuroartex_credential_correlate" {
			credTool = tool
			break
		}
	}
	if credTool == nil {
		t.Fatal("credential_correlate tool not found")
	}
	input, _ := json.Marshal(map[string]string{"action": "stats"})
	result, err := credTool.Call(context.Background(), input, &actool.ToolContext{})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Content) == 0 {
		t.Fatal("empty result")
	}
}

func TestAdversaryProfileListTool(t *testing.T) {
	tb := testBridge(t)
	tools := tb.ExtraTools()
	var tool actool.CoreTool
	for _, tt := range tools {
		if tt.Name() == "neuroartex_adversary_profile" {
			tool = tt
			break
		}
	}
	if tool == nil {
		t.Fatal("adversary_profile tool not found")
	}
	input, _ := json.Marshal(map[string]any{"list": true})
	result, err := tool.Call(context.Background(), input, &actool.ToolContext{})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Content) == 0 {
		t.Fatal("empty result")
	}
}
