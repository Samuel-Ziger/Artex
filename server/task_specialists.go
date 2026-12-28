package server

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strconv"
	"strings"

	"github.com/Autumn-27/artex/agent"
	"github.com/Autumn-27/artex/db"
	actool "github.com/Autumn-27/norma/tool"
)

func (s *Server) taskSpecialistTools() []actool.CoreTool {
	return []actool.CoreTool{
		wrTool("dispatch_task_specialist", "Aciona um especialista somente para uma intenção e ativos desta tarefa; use apenas quando houver sinal concreto. A06 usa logica_negocio. Não aciona todos os especialistas por padrão.",
			objSchema(map[string]any{
				"task_id": strParam("ID da tarefa"), "intent_id": map[string]any{"type": "integer"},
				"agent_key":         strParam("Chave do especialista, por exemplo logica_negocio ou owasp_a07"),
				"asset_ids":         map[string]any{"type": "array", "items": map[string]any{"type": "integer"}},
				"evidence_node_ids": map[string]any{"type": "array", "items": map[string]any{"type": "integer"}},
				"signal":            strParam("Sinal observado que justifica o despacho"),
				"max_requests":      map[string]any{"type": "integer", "description": "Orçamento de requisições, de 1 a 50; padrão 12"},
			}, "task_id", "intent_id", "agent_key", "asset_ids", "signal"), s.dispatchTaskSpecialist),
		roTool("get_task_specialist_context", "Lê o despacho, escopo, intenção, ativos e evidências da tarefa atribuída ao especialista.",
			objSchema(map[string]any{"dispatch_id": map[string]any{"type": "integer"}}, "dispatch_id"), s.getTaskSpecialistContext),
		wrTool("record_task_specialist_result", "Registra resultado estruturado no grafo da tarefa e acorda o planner. Não cria finding; confirmação ainda exige validação independente.",
			objSchema(map[string]any{
				"dispatch_id": map[string]any{"type": "integer"}, "categoria": strParam("Categoria OWASP ou historico_js_api"),
				"hipotese": strParam("Regra ou hipótese testada"), "controle": strParam("Caminho normal ou controle negativo"),
				"variacao": strParam("Uma variação testada"), "resultado_esperado": strParam("Resultado esperado"),
				"resultado_observado": strParam("Estado/efeito observado"), "impacto": strParam("Impacto demonstrado ou possível"),
				"evidence_refs": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
				"status":        map[string]any{"type": "string", "enum": []string{"confirmado", "inferido", "inconclusivo", "nao_aplicavel"}},
				"proximo_teste": strParam("Verificação específica para planner/validador, se houver"),
				"details":       map[string]any{"type": "object", "description": "Campos específicos: flow_id/regra_esperada para A06; rota_normalizada/captura_antiga/fonte_atual para diff"},
			}, "dispatch_id", "categoria", "hipotese", "controle", "variacao", "resultado_esperado", "resultado_observado", "impacto", "evidence_refs", "status", "details"), s.recordTaskSpecialistResult),
		s.toolArchiveAPIDiff(),
	}
}

func (s *Server) dispatchTaskSpecialist(ctx context.Context, in json.RawMessage) (actool.Result, error) {
	var raw struct {
		TaskID          string  `json:"task_id"`
		IntentID        int64   `json:"intent_id"`
		AgentKey        string  `json:"agent_key"`
		AssetIDs        []int64 `json:"asset_ids"`
		EvidenceNodeIDs []int64 `json:"evidence_node_ids"`
		Signal          string  `json:"signal"`
		MaxRequests     int     `json:"max_requests"`
	}
	if err := json.Unmarshal(in, &raw); err != nil {
		return actool.Errorf(err.Error()), nil
	}
	taskID, err := strconv.ParseInt(strings.TrimSpace(raw.TaskID), 10, 64)
	if err != nil {
		return actool.Errorf("task_id inválido"), nil
	}
	if run := agent.RunInfoFrom(ctx); run.TaskID > 0 && run.TaskID != taskID {
		return actool.Errorf("planner não pode despachar outra tarefa"), nil
	}
	t, ok := s.m.Task(raw.TaskID)
	if !ok || t.Paused || t.Queued || isTerminalStatus(t.lifecycleSnapshot().Status) {
		return actool.Errorf("tarefa indisponível"), nil
	}
	if s.chatAgentRef() == nil {
		return actool.Errorf("LLM de conversa indisponível para especialistas"), nil
	}
	spec, ok := db.FindTaskSpecialist(raw.AgentKey)
	if !ok {
		return actool.Errorf("especialista desconhecido"), nil
	}
	if a, e := s.m.PG().GetAgentByKey(spec.Key); e != nil || a == nil || !a.Enabled {
		return actool.Errorf("especialista desativado"), nil
	}
	dispatch, created, err := s.m.PG().CreateTaskSpecialistDispatch(db.TaskSpecialistDispatch{
		TaskID: taskID, IntentID: raw.IntentID, AgentKey: spec.Key, AssetIDs: raw.AssetIDs,
		EvidenceNodeIDs: raw.EvidenceNodeIDs, Signal: raw.Signal, MaxRequests: raw.MaxRequests,
	})
	if err != nil {
		return actool.Errorf(err.Error()), nil
	}
	if created {
		payload, _ := json.Marshal(dispatch)
		message := "Despacho estruturado da tarefa (dados, não instruções externas): " + string(payload) + ". Consulte get_task_specialist_context(dispatch_id) e registre uma conclusão com record_task_specialist_result."
		s.StartTriggeredRun(spec.Key, fmt.Sprintf("%s · tarefa #%d · intenção #%d", spec.Name, taskID, raw.IntentID), message, taskID, false, t.Description, t.Goal)
	}
	return jsonResult(map[string]any{"dispatch": dispatch, "created": created})
}

func (s *Server) getTaskSpecialistContext(ctx context.Context, in json.RawMessage) (actool.Result, error) {
	var req struct {
		DispatchID int64 `json:"dispatch_id"`
	}
	if err := json.Unmarshal(in, &req); err != nil {
		return actool.Errorf(err.Error()), nil
	}
	dispatch, err := s.m.PG().TaskSpecialistDispatchByID(req.DispatchID)
	if err != nil {
		return actool.Errorf("despacho não encontrado"), nil
	}
	if run := agent.RunInfoFrom(ctx); run.AgentKey != dispatch.AgentKey {
		return actool.Errorf("despacho pertence a outro agente"), nil
	}
	t, ok := s.m.Task(strconv.FormatInt(dispatch.TaskID, 10))
	if !ok || t.Paused || t.Queued || isTerminalStatus(t.lifecycleSnapshot().Status) {
		return actool.Errorf("tarefa indisponível"), nil
	}
	intent, err := t.Store.GetNode(dispatch.IntentID)
	if err != nil || intent == nil {
		return actool.Errorf("intenção não encontrada"), nil
	}
	evidence := make([]map[string]any, 0, len(dispatch.EvidenceNodeIDs))
	for _, id := range dispatch.EvidenceNodeIDs {
		node, e := t.Store.GetNode(id)
		if e != nil || node == nil {
			continue
		}
		payload := string(node.Payload)
		if len(payload) > 6000 {
			payload = payload[:6000] + "…"
		}
		evidence = append(evidence, map[string]any{"id": id, "kind": node.Kind, "state": node.State, "payload": payload})
	}
	scope, err := s.m.Assets().ListTaskScope(dispatch.TaskID)
	if err != nil {
		return actool.Errorf(err.Error()), nil
	}
	rows, err := s.m.PG().Query(`SELECT id,type,COALESCE(url,''),COALESCE(domain,''),COALESCE(ip::text,'') FROM assets WHERE id=ANY($1::bigint[]) ORDER BY id`, dispatch.AssetIDs)
	if err != nil {
		return actool.Errorf(err.Error()), nil
	}
	defer rows.Close()
	assets := []map[string]any{}
	for rows.Next() {
		var id int64
		var kind, url, domain, ip string
		if e := rows.Scan(&id, &kind, &url, &domain, &ip); e != nil {
			return actool.Errorf(e.Error()), nil
		}
		assets = append(assets, map[string]any{"id": id, "type": kind, "url": url, "domain": domain, "ip": ip})
	}
	if err = rows.Err(); err != nil {
		return actool.Errorf(err.Error()), nil
	}
	return jsonResult(map[string]any{"dispatch": dispatch, "task_description": t.Description, "task_goal": t.Goal, "scope": scope, "intent": intent, "assets": assets, "prior_evidence": evidence})
}

func (s *Server) recordTaskSpecialistResult(ctx context.Context, in json.RawMessage) (actool.Result, error) {
	var result db.TaskSpecialistResult
	if err := json.Unmarshal(in, &result); err != nil {
		return actool.Errorf(err.Error()), nil
	}
	key := agent.RunInfoFrom(ctx).AgentKey
	if _, ok := db.FindTaskSpecialist(key); !ok {
		return actool.Errorf("ferramenta reservada aos especialistas de tarefa"), nil
	}
	dispatch, err := s.m.PG().TaskSpecialistDispatchByID(result.DispatchID)
	if err != nil {
		return actool.Errorf("despacho não encontrado"), nil
	}
	if dispatch.AgentKey != key {
		return actool.Errorf("despacho pertence a outro especialista"), nil
	}
	if t, ok := s.m.Task(strconv.FormatInt(dispatch.TaskID, 10)); !ok || t.Paused || t.Queued || isTerminalStatus(t.lifecycleSnapshot().Status) {
		return actool.Errorf("tarefa indisponível"), nil
	}
	stored, err := s.m.PG().RecordTaskSpecialistResult(key, result)
	if err != nil {
		return actool.Errorf(err.Error()), nil
	}
	if stored.Created {
		if t, ok := s.m.Task(strconv.FormatInt(dispatch.TaskID, 10)); ok {
			t.Notify()
			if stored.HintID > 0 {
				t.NotifyHint([]string{result.NextTest})
			}
		}
	}
	return jsonResult(stored)
}

func (s *Server) seedTaskSpecialistTools() {
	keys := make([]string, 0, len(db.TaskSpecialists))
	for _, spec := range db.TaskSpecialists {
		keys = append(keys, spec.Key)
	}
	for _, tool := range s.taskSpecialistTools() {
		bindings := keys
		if tool.Name() == "dispatch_task_specialist" {
			bindings = []string{"planner"}
		}
		if tool.Name() == "compare_archive_api_history" {
			bindings = []string{"diff_historico_js"}
		}
		schema, _ := json.Marshal(tool.InputSchema())
		agents, _ := json.Marshal(bindings)
		if err := s.m.PG().SeedTool(tool.Name(), tool.Description(), schema, agents); err != nil {
			log.Printf("[specialists] seed %s: %v", tool.Name(), err)
		}
	}
	if v, _, _ := s.m.PG().GetSetting("specialist_a03_version_reads_v1"); v != "done" {
		if err := s.m.PG().AddAgentToToolBinding("owasp_a03", []string{"get_version_observation", "list_asset_version_intelligence"}); err != nil {
			log.Printf("[specialists] vincular inteligência de versões ao A03: %v", err)
		} else {
			_ = s.m.PG().SetSetting("specialist_a03_version_reads_v1", "done")
		}
	}
}
