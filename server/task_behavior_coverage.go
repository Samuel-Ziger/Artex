package server

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/BaaRai/NeuroArtex/agent"
	actool "github.com/Autumn-27/norma/tool"
)

func (s *Server) recordBehaviorCoverage(ctx context.Context, raw json.RawMessage) (actool.Result, error) {
	var input struct {
		DispatchID   int64    `json:"dispatch_id"`
		AssetID      int64    `json:"asset_id"`
		Route        string   `json:"route"`
		Method       string   `json:"method"`
		Role         string   `json:"role"`
		ObjectState  string   `json:"object_state"`
		TestType     string   `json:"test_type"`
		Outcome      string   `json:"outcome"`
		Reason       string   `json:"reason"`
		EvidenceRefs []string `json:"evidence_refs"`
	}
	if json.Unmarshal(raw, &input) != nil {
		return actool.Errorf("entrada inválida"), nil
	}
	dispatch, err := s.m.PG().TaskSpecialistDispatchByID(input.DispatchID)
	if err != nil {
		return actool.Errorf("despacho inexistente"), nil
	}
	run := agent.RunInfoFrom(ctx)
	if run.AgentKey != dispatch.AgentKey || !specialistDispatchSessionAllowed(run.SessionID, dispatch) {
		return actool.Errorf("cobertura reservada ao especialista despachado"), nil
	}
	if task, ok := s.m.Task(strconv.FormatInt(dispatch.TaskID, 10)); !ok || task.Paused || task.Queued || isTerminalStatus(task.lifecycleSnapshot().Status) {
		return actool.Errorf("tarefa indisponível"), nil
	}
	if input.AssetID <= 0 {
		return actool.Errorf("asset_id obrigatório"), nil
	}
	owned := false
	for _, id := range dispatch.AssetIDs {
		if id == input.AssetID {
			owned = true
			break
		}
	}
	if !owned {
		return actool.Errorf("ativo fora do despacho"), nil
	}
	input.Route = strings.TrimSpace(input.Route)
	input.Method = strings.ToUpper(strings.TrimSpace(input.Method))
	input.Role = strings.TrimSpace(input.Role)
	input.ObjectState = strings.TrimSpace(input.ObjectState)
	input.TestType = strings.TrimSpace(input.TestType)
	if len(input.Route) == 0 || len(input.Route) > 1000 || len(input.Method) == 0 || len(input.Method) > 16 || len(input.Role) == 0 || len(input.Role) > 100 || len(input.ObjectState) == 0 || len(input.ObjectState) > 100 || len(input.TestType) == 0 || len(input.TestType) > 100 || len(input.Reason) > 2000 || len(input.EvidenceRefs) > 20 {
		return actool.Errorf("campos de cobertura inválidos"), nil
	}
	switch input.Outcome {
	case "tested_positive", "tested_negative", "untested", "inconclusive":
	default:
		return actool.Errorf("resultado de cobertura inválido"), nil
	}
	if input.Outcome == "untested" && input.Reason == "" {
		return actool.Errorf("informe por que o teste não foi feito"), nil
	}
	refs, _ := json.Marshal(input.EvidenceRefs)
	var id int64
	err = s.m.PG().QueryRow(`INSERT INTO task_behavior_coverage(task_id,intent_id,asset_id,route,method,role_name,object_state,test_type,outcome,reason,evidence_refs)
VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11::jsonb)
ON CONFLICT(task_id,route,method,role_name,object_state,test_type) DO UPDATE SET
intent_id=EXCLUDED.intent_id,asset_id=EXCLUDED.asset_id,outcome=EXCLUDED.outcome,reason=EXCLUDED.reason,evidence_refs=EXCLUDED.evidence_refs,created_at=now()
RETURNING id`, dispatch.TaskID, dispatch.IntentID, input.AssetID, input.Route, input.Method, input.Role, input.ObjectState, input.TestType, input.Outcome, input.Reason, string(refs)).Scan(&id)
	if err != nil {
		return actool.Errorf("não foi possível registrar cobertura"), nil
	}
	return jsonResult(map[string]any{"id": id, "task_id": dispatch.TaskID, "outcome": input.Outcome})
}

func (s *Server) listBehaviorCoverage(ctx context.Context, raw json.RawMessage) (actool.Result, error) {
	var input struct {
		TaskID int64 `json:"task_id"`
	}
	if json.Unmarshal(raw, &input) != nil || input.TaskID <= 0 {
		return actool.Errorf("task_id inválido"), nil
	}
	run := agent.RunInfoFrom(ctx)
	if run.TaskID != input.TaskID {
		return actool.Errorf("cobertura restrita ao planner da tarefa"), nil
	}
	rows, err := s.m.PG().Query(`SELECT id,asset_id,route,method,role_name,object_state,test_type,outcome,reason,evidence_refs FROM task_behavior_coverage WHERE task_id=$1 ORDER BY created_at DESC LIMIT 300`, input.TaskID)
	if err != nil {
		return actool.Errorf("falha ao consultar cobertura"), nil
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id, assetID int64
		var route, method, role, state, typ, outcome, reason string
		var refs []byte
		if err := rows.Scan(&id, &assetID, &route, &method, &role, &state, &typ, &outcome, &reason, &refs); err != nil {
			return actool.Errorf("falha ao ler cobertura"), nil
		}
		items = append(items, map[string]any{"id": id, "asset_id": assetID, "route": route, "method": method, "role": role, "object_state": state, "test_type": typ, "outcome": outcome, "reason": reason, "evidence_refs": json.RawMessage(refs)})
	}
	if rows.Err() != nil {
		return actool.Errorf("falha ao ler cobertura"), nil
	}
	return jsonResult(map[string]any{"items": items})
}
