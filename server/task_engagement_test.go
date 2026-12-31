package server

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/BaaRai/NeuroArtex/db"
)

func TestPrepareTaskEngagementKeepsScopeAndRulesTogether(t *testing.T) {
	prepared, rules, description, restrictions, err := prepareTaskEngagement(
		"Auditar aplicação autorizada", []string{"https://api.example.com/", "*.example.org"},
		[]string{"admin.example.org"}, "Até duas requisições por segundo; apenas contas próprias.",
		[]db.TaskInterceptRuleInput{{Enabled: true, Action: "block", Kind: "exact_ip", Pattern: "192.0.2.5"}}, nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(prepared.In) != 2 || len(prepared.Out) != 1 || len(prepared.Scopes) != 2 || len(rules) != 4 {
		t.Fatalf("escopo incompleto: %+v, rules=%+v", prepared, rules)
	}
	if !prepared.Scopes[0].ApprovedByOperator || !strings.Contains(description, "admin.example.org") || !strings.Contains(description, restrictions) {
		t.Fatalf("contexto e grants não foram preservados: %+v / %q", prepared.Scopes, description)
	}
}

func TestCreateTaskPersistsEngagementBeforeLaunch(t *testing.T) {
	g := newGateServer(t) // server context is cancelled; no planner or worker runs
	host := fmt.Sprintf("scope-%d.example.test", time.Now().UnixNano())
	body, _ := json.Marshal(map[string]any{
		"name": "programa de teste", "description": "Pesquisa autorizada",
		"goal":               "Verificar somente https://" + host + " com evidência reproduzível e respeitar o escopo e os limites do programa.",
		"scope_targets":      []string{host, "192.0.2.10"},
		"excluded_targets":   []string{"admin.example.test"},
		"scope_restrictions": "No máximo duas requisições por segundo e somente objetos próprios.",
		"target_gate":        true, "turbo": false,
	})
	code, created := g.do(t, "POST", "/api/tasks", string(body))
	if code != 201 {
		t.Fatalf("create HTTP %d: %+v", code, created)
	}
	id, _ := strconv.ParseInt(fmt.Sprint(created["id"]), 10, 64)
	if id <= 0 {
		t.Fatalf("id inválido: %+v", created)
	}
	g.cleanupTask(t, strconv.FormatInt(id, 10))
	stored, err := g.m.pg.GetTask(id)
	if err != nil || stored == nil {
		t.Fatalf("tarefa não persistida: %v", err)
	}
	if len(stored.ScopeTargets) != 2 || len(stored.ExcludedTargets) != 1 || stored.ScopeRestrictions == "" || !stored.TargetGate || stored.Turbo {
		t.Fatalf("campos de escopo ou gate perdidos: %+v", stored)
	}
	if !strings.Contains(stored.Description, "No máximo duas requisições") {
		t.Fatal("as restrições não chegaram ao contexto da tarefa")
	}
	grants, err := g.m.pg.TaskEgressGrants(id)
	if err != nil || len(grants) != 2 {
		t.Fatalf("grants não foram gravadas com a tarefa: %+v, %v", grants, err)
	}
	rules, err := g.m.pg.Assets().ListTaskInterceptRules(id)
	if err != nil || len(rules) != 3 {
		t.Fatalf("allow/block não foram gravados: %+v, %v", rules, err)
	}
}

func TestCreateTaskRejectsPathExclusionBeforePublishing(t *testing.T) {
	g := newGateServer(t)
	name := fmt.Sprintf("rejected-path-scope-%d", time.Now().UnixNano())
	body, _ := json.Marshal(map[string]any{
		"name": name, "description": "Pesquisa autorizada",
		"goal":             "Verificar apenas https://example.test/ e registrar evidências reproduzíveis dentro do escopo indicado pelo programa.",
		"scope_targets":    []string{"example.test"},
		"excluded_targets": []string{"https://example.test/admin/*"},
		"target_gate":      true, "turbo": false,
	})
	code, _ := g.do(t, "POST", "/api/tasks", string(body))
	if code != 400 {
		t.Fatalf("exclusão por caminho retornou HTTP %d, esperado 400", code)
	}
	var count int
	if err := g.m.pg.QueryRow(`SELECT count(*) FROM tasks WHERE name=$1`, name).Scan(&count); err != nil || count != 0 {
		t.Fatalf("tarefa recusada foi publicada: count=%d err=%v", count, err)
	}
}

func TestPrepareTaskEngagementRejectsWaysToWidenScope(t *testing.T) {
	off := false
	for _, tc := range []struct {
		name              string
		targets, excluded []string
		restrictions      string
		custom            []db.TaskInterceptRuleInput
		gate              *bool
	}{
		{"missing allowed targets", nil, []string{"admin.example.com"}, "", nil, nil},
		{"gate disabled", []string{"example.com"}, nil, "", nil, &off},
		{"extra allow rule", []string{"api.example.com"}, nil, "", []db.TaskInterceptRuleInput{{Action: "allow", Enabled: true, Kind: "domain_suffix", Pattern: "example.com"}}, nil},
		{"path exclusion", []string{"example.com"}, []string{"https://example.com/admin"}, "", nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, _, _, err := prepareTaskEngagement("audit", tc.targets, tc.excluded, tc.restrictions, tc.custom, tc.gate); err == nil {
				t.Fatal("unsafe scope accepted")
			}
		})
	}
}
