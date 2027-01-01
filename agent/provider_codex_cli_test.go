package agent

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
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

func TestCodexCLIRepairsMalformedToolArgumentsBeforeReturning(t *testing.T) {
	path := filepath.Join(t.TempDir(), "fake-codex")
	script := `#!/bin/sh
answer=''
previous=''
for arg in "$@"; do
  if [ "$previous" = '--output-last-message' ]; then answer="$arg"; fi
  previous="$arg"
done
counter="$0.count"
if [ -f "$counter" ]; then count=$(cat "$counter"); else count=0; fi
count=$((count + 1))
printf '%s' "$count" > "$counter"
if [ "$count" -eq 1 ]; then
  printf '%s' '{"text":"","tool_calls":[{"name":"Bash","input_json":"command= pwd"}]}' > "$answer"
else
  printf '%s' '{"text":"","tool_calls":[{"name":"Bash","input_json":"{\"command\":\"pwd\"}"}]}' > "$answer"
fi
`
	if err := os.WriteFile(path, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	p := &codexCLIProvider{bin: path, model: "gpt-6-sol", effort: "ultra", workdir: t.TempDir()}
	message, stop, _, err := p.Complete(context.Background(), llm.CompletionRequest{Tools: []llm.ToolSchema{{Name: "Bash"}}})
	if err != nil || stop != "tool_use" || len(message.Content) != 1 || string(message.Content[0].Input) != `{"command":"pwd"}` {
		t.Fatalf("mensagem=%#v, término=%q, erro=%v", message, stop, err)
	}
	count, err := os.ReadFile(path + ".count")
	if err != nil || string(count) != "2" {
		t.Fatalf("chamadas=%q, erro=%v", count, err)
	}
}

func TestCodexCLIProviderUsesAvailableDaybreakModelsAndHighestEffort(t *testing.T) {
	cacheDir := t.TempDir()
	t.Setenv("CODEX_HOME", cacheDir)
	bin, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("ARTEX_CODEX_BIN", bin)
	cache := `{"models":[
		{"slug":"gpt-6-sol","visibility":"list","available_access_programs":{"cyber":["standard","daybreak_blue"],"daybreak_availability":"available"},"supported_reasoning_levels":[{"effort":"low"},{"effort":"max"},{"effort":"ultra"}]},
		{"slug":"gpt-6-luna","visibility":"list","available_access_programs":{"cyber":["standard","daybreak_blue"],"daybreak_availability":"available"},"supported_reasoning_levels":[{"effort":"low"},{"effort":"max"}]},
		{"slug":"gpt-5.6-terra","visibility":"list","available_access_programs":{"cyber":["daybreak_blue"],"daybreak_availability":"available"},"supported_reasoning_levels":[{"effort":"high"},{"effort":"ultra"}]},
		{"slug":"gpt-reserve","visibility":"hide","available_access_programs":{"cyber":["daybreak_blue"],"daybreak_availability":"available"},"supported_reasoning_levels":[{"effort":"max"}]},
		{"slug":"gpt-6.2-sol","visibility":"list","available_access_programs":{"cyber":["standard"],"daybreak_availability":"unavailable_for_model"},"supported_reasoning_levels":[{"effort":"max"}]}
	]}`
	if err := os.WriteFile(filepath.Join(cacheDir, "models_cache.json"), []byte(cache), 0600); err != nil {
		t.Fatal(err)
	}
	models, err := CodexCLIDaybreakModels()
	if err != nil || len(models) != 3 {
		t.Fatalf("models=%+v, err=%v", models, err)
	}
	for _, tc := range []struct{ model, max string }{
		{"gpt-6-sol", "ultra"}, {"gpt-6-luna", "max"}, {"gpt-5.6-terra", "ultra"},
	} {
		provider, err := newCodexCLIProvider(Config{CodexCLI: true, Model: tc.model})
		if err != nil || provider.(*codexCLIProvider).effort != tc.max {
			t.Errorf("model %q provider=%+v, err=%v; want effort %q", tc.model, provider, err, tc.max)
		}
	}
	for _, tc := range []struct{ model, effort string }{
		{"gpt-6-luna", "ultra"}, {"gpt-reserve", "max"}, {"gpt-6.2-sol", "max"}, {"gpt-4o", "max"},
	} {
		if _, err := newCodexCLIProvider(Config{CodexCLI: true, Model: tc.model, ReasoningEffort: tc.effort}); err == nil {
			t.Errorf("accepted unavailable model/effort %q/%q", tc.model, tc.effort)
		}
	}
	if effort, err := ResolveCodexCLIDaybreakEffort("gpt-6-luna", "high"); err == nil || effort != "" {
		t.Errorf("accepted effort not listed for Luna: effort=%q err=%v", effort, err)
	}
}

func TestCodexCLIProviderFailsClosedWithoutModelCatalog(t *testing.T) {
	t.Setenv("CODEX_HOME", t.TempDir())
	_, err := newCodexCLIProvider(Config{CodexCLI: true, Model: "gpt-6-sol"})
	if err == nil || !strings.Contains(err.Error(), "catálogo") {
		t.Fatalf("missing catalog must fail before CLI launch: %v", err)
	}
}
