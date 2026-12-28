package agent

import (
	"encoding/json"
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

func TestCodexCLIOutputAcceptsWrappedToolJSON(t *testing.T) {
	for _, input := range []string{`{"command":"pwd"}`, `"{\"command\":\"pwd\"}"`, "```json\n{\"command\":\"pwd\"}\n```"} {
		encoded, err := json.Marshal(input)
		if err != nil {
			t.Fatal(err)
		}
		raw := []byte(`{"text":"","tool_calls":[{"name":"Bash","input_json":` + string(encoded) + `}]}`)
		message, _, err := parseCodexOutput(raw, []llm.ToolSchema{{Name: "Bash"}})
		if err != nil || len(message.Content) != 1 || string(message.Content[0].Input) != `{"command":"pwd"}` {
			t.Fatalf("entrada=%q, mensagem=%#v, erro=%v", input, message, err)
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
