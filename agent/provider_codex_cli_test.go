package agent

import (
	"strings"
	"testing"

	"github.com/Autumn-27/norma/llm"
)

func TestCodexCLIOutputPreservesARTEXToolCall(t *testing.T) {
	tools := []llm.ToolSchema{{Name: "record_fact"}}
	message, stop, err := parseCodexOutput([]byte(`{"text":"","tool_calls":[{"name":"record_fact","input_json":"{\"summary\":\"teste\"}"}]}`), tools)
	if err != nil {
		t.Fatal(err)
	}
	if stop != "tool_use" || len(message.Content) != 1 {
		t.Fatalf("stop=%q content=%#v", stop, message.Content)
	}
	call := message.Content[0]
	if call.Type != llm.BlockToolUse || call.Name != "record_fact" || string(call.Input) != `{"summary":"teste"}` || call.ID == "" {
		t.Fatalf("tool call was not preserved: %#v", call)
	}
}

func TestCodexCLIOutputRejectsInvalidToolCalls(t *testing.T) {
	for _, raw := range []string{
		`{"text":"","tool_calls":[{"name":"unknown","input_json":"{}"}]}`,
		`{"text":"","tool_calls":[{"name":"record_fact","input_json":"[]"}]}`,
		`{"text":"","tool_calls":[]}`,
	} {
		if _, _, err := parseCodexOutput([]byte(raw), []llm.ToolSchema{{Name: "record_fact"}}); err == nil {
			t.Errorf("accepted invalid response %s", raw)
		}
	}
}

func TestCodexCLIProviderRestrictsDaybreakToSol(t *testing.T) {
	for _, model := range []string{"gpt-4o", "gpt-6", ""} {
		_, err := newCodexCLIProvider(Config{CodexCLI: true, Model: model})
		if err == nil || !strings.Contains(err.Error(), "Sol") {
			t.Errorf("model %q should be rejected before starting CLI: %v", model, err)
		}
	}
}
