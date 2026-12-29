package intercept

import (
	"context"
	"strconv"
	"testing"

	"github.com/Autumn-27/artex/db"
)

func TestScopeCandidatesExplicitHosts(t *testing.T) {
	for _, tc := range []struct{ input, host string }{
		{"https://app.example.test/login?q=1", "app.example.test"},
		{"app.example.test:8443", "app.example.test"},
		{"app.example.test/path", "app.example.test"},
		{"192.0.2.1", "192.0.2.1"},
	} {
		domains, ips, _ := scopeCandidates(tc.input)
		found := false
		for _, v := range append(domains, ips...) {
			if v == tc.host {
				found = true
			}
		}
		if !found {
			t.Errorf("%q não produziu %q", tc.input, tc.host)
		}
	}
}

func TestExplicitTargetFieldsAvoidPassiveQueries(t *testing.T) {
	for _, key := range []string{"query", "text", "message", "prompt", "code"} {
		if explicitTargetField(key) {
			t.Errorf("%s foi tratado como destino de rede", key)
		}
	}
	if !explicitTargetField("target_url") || !explicitTargetField("host") {
		t.Fatal("campos de destino ausentes")
	}
}

func TestToolScopeBlocksExcludedMCPAndShellTargets(t *testing.T) {
	dsn, _, err := db.DSN()
	if err != nil {
		t.Skip("banco de teste não configurado")
	}
	d, err := db.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	scope, err := db.PrepareEngagementScope([]string{"*.example.test"}, []string{"admin.example.test"})
	if err != nil {
		t.Fatal(err)
	}
	task, err := d.CreateTaskWithOptions("escopo de teste", "verificar", db.TaskCreateOptions{InterceptRules: scope.Rules})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = d.Exec(`DELETE FROM tasks WHERE id=$1`, task.ID)
		_, _ = d.Exec(`DELETE FROM explorations WHERE id=$1`, task.ExplorationID)
	})
	ctx := WithTaskContext(context.Background(), strconv.FormatInt(task.ID, 10), "worker", nil)
	i := New(d)
	for _, tc := range []struct {
		tool, raw string
		allowed   bool
	}{
		{"Bash", `{"command":"curl https://app.example.test/"}`, true},
		{"Bash", `{"command":"curl https://admin.example.test/"}`, false},
		{"mcp__browser__navigate", `{"url":"https://admin.example.test/"}`, false},
		{"mcp__browser__navigate", `{"url":"https://app.example.test/"}`, true},
	} {
		allowed, _ := i.CheckTaskToolScope(ctx, tc.tool, []byte(tc.raw))
		if allowed != tc.allowed {
			t.Errorf("%s %s: %v", tc.tool, tc.raw, allowed)
		}
	}
}
