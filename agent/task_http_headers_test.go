package agent

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	actool "github.com/Autumn-27/norma/tool"
)

func TestTaskWebFetchFailsClosedWithoutURLRuleHook(t *testing.T) {
	taskHeaderHooks.RLock()
	oldHeaderCheck, oldFetch := taskHeaderHooks.check, taskHeaderHooks.fetch
	taskHeaderHooks.RUnlock()
	taskURLBlockHooks.RLock()
	oldURLCheck := taskURLBlockHooks.check
	taskURLBlockHooks.RUnlock()
	t.Cleanup(func() {
		SetTaskRequiredHeaderHooks(oldHeaderCheck, oldFetch)
		SetTaskURLBlockWebFetchCheck(oldURLCheck)
	})
	SetTaskRequiredHeaderHooks(func(int64) (bool, error) { return false, nil }, func(int64) actool.CoreTool {
		return actool.NewWebFetch(actool.WebFetchConfig{})
	})
	SetTaskURLBlockWebFetchCheck(nil)
	ctx := WithRunInfo(context.Background(), RunInfo{TaskID: 77})
	tool := taskRequiredWebFetch(ctx)
	if tool == nil {
		t.Fatal("WebFetch padrão foi oferecido sem verificador das exclusões URL")
	}
	result, err := tool.Call(ctx, json.RawMessage(`{"url":"https://approved.example/"}`), nil)
	if err != nil || !result.IsError || !strings.Contains(result.Flatten(), "política HTTP da tarefa indisponível") {
		t.Fatalf("WebFetch sem verificador não foi bloqueado: %v, %v", result, err)
	}
}
