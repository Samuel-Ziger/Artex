package server

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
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

func (s *Server) listTaskSpecialistDispatches(w http.ResponseWriter, r *http.Request) {
	id, ok := pathInt(r, "id")
	if !ok {
		writeErr(w, 400, "ID de tarefa inválido")
		return
	}
	if _, found := s.m.Task(strconv.FormatInt(id, 10)); !found {
		writeErr(w, 404, "tarefa não encontrada")
		return
	}
	items, err := s.m.PG().ListTaskSpecialistDispatches(id)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"items": items})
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
		s.StartTaskSpecialistRun(triggeredRun{agentKey: spec.Key, title: fmt.Sprintf("%s · tarefa #%d · intenção #%d", spec.Name, taskID, raw.IntentID), message: message, taskID: taskID, taskDesc: t.Description, taskGoal: t.Goal, dispatchID: dispatch.ID})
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
	} else if !specialistDispatchSessionAllowed(run.SessionID, dispatch) {
		return actool.Errorf("despacho pertence a outra conversa"), nil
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
	intentPayload := string(intent.Payload)
	if len(intentPayload) > 4000 {
		intentPayload = intentPayload[:4000] + "…"
	}
	if len(scope) > 30 {
		scope = scope[:30]
	}
	spec, _ := db.FindTaskSpecialist(dispatch.AgentKey)
	return jsonResult(map[string]any{"dispatch": dispatch, "categoria_obrigatoria": spec.Category, "task_description": trunc(t.Description, 1200), "task_goal": trunc(t.Goal, 1200), "scope": scope, "intent": map[string]any{"id": intent.ID, "state": intent.State, "payload": intentPayload}, "assets": assets, "prior_evidence": evidence})
}

func (s *Server) recordTaskSpecialistResult(ctx context.Context, in json.RawMessage) (actool.Result, error) {
	var result db.TaskSpecialistResult
	if err := json.Unmarshal(in, &result); err != nil {
		return actool.Errorf(err.Error()), nil
	}
	key := agent.RunInfoFrom(ctx).AgentKey
	spec, ok := db.FindTaskSpecialist(key)
	if !ok {
		return actool.Errorf("ferramenta reservada aos especialistas de tarefa"), nil
	}
	// A categoria identifica o agente que executou o despacho, não uma escolha
	// livre do modelo. O banco continua a validar o contrato do resultado.
	result.Category = spec.Category
	dispatch, err := s.m.PG().TaskSpecialistDispatchByID(result.DispatchID)
	if err != nil {
		return actool.Errorf("despacho não encontrado"), nil
	}
	if dispatch.AgentKey != key {
		return actool.Errorf("despacho pertence a outro especialista"), nil
	}
	if !specialistDispatchSessionAllowed(agent.RunInfoFrom(ctx).SessionID, dispatch) {
		return actool.Errorf("despacho pertence a outra conversa"), nil
	}
	if t, ok := s.m.Task(strconv.FormatInt(dispatch.TaskID, 10)); !ok || t.Paused || t.Queued || isTerminalStatus(t.lifecycleSnapshot().Status) {
		return actool.Errorf("tarefa indisponível"), nil
	}
	stored, err := s.m.PG().RecordTaskSpecialistResult(key, result)
	if err != nil {
		return actool.Errorf(err.Error()), nil
	}
	if stored.Created {
		if result.Status == "confirmado" && key != "validador_independente" {
			s.scheduleIndependentValidation(dispatch, stored.NodeID, result)
		}
		s.scheduleFollowOnSpecialist(dispatch, stored.NodeID, result)
		if t, ok := s.m.Task(strconv.FormatInt(dispatch.TaskID, 10)); ok {
			t.Notify()
			if stored.HintID > 0 {
				t.NotifyHint([]string{result.NextTest})
			}
		}
	}
	return jsonResult(stored)
}

func specialistDispatchSessionAllowed(sessionID string, d db.TaskSpecialistDispatch) bool {
	if d.ConversationID == nil || (d.Status != "running" && d.Status != "completed") {
		return false
	}
	base := fmt.Sprintf("conv-%d", *d.ConversationID)
	return sessionID == base || sessionID == base+"-llm1" || sessionID == base+"-llm2"
}

// recoverRejectedSpecialistResults preserves work that reached the result tool
// but was rejected solely because the model supplied a free-form category.
// The category is derived from the trusted agent key, and all other database
// validations still apply. The failed conversation is never rerun against the
// target just to repeat a result it already produced.
func (s *Server) recoverRejectedSpecialistResults() {
	if s.m == nil || s.m.PG() == nil {
		return
	}
	rows, err := s.m.PG().Query(`SELECT d.id, ca.detail FROM task_specialist_dispatches d
JOIN LATERAL (SELECT detail FROM conversation_activities
  WHERE conversation_id=d.conversation_id AND kind='tool_use' AND tool='record_task_specialist_result'
  ORDER BY id DESC LIMIT 1) ca ON true
WHERE d.status='failed' AND EXISTS (
  SELECT 1 FROM conversation_activities e WHERE e.conversation_id=d.conversation_id
  AND e.kind='tool_result' AND e.tool='record_task_specialist_result'
  AND e.is_error AND e.summary='categoria diferente do especialista')
ORDER BY d.id LIMIT 100`)
	if err != nil {
		log.Printf("[specialists] recuperação: %v", err)
		return
	}
	type candidate struct {
		id     int64
		detail string
	}
	var candidates []candidate
	for rows.Next() {
		var c candidate
		if err := rows.Scan(&c.id, &c.detail); err != nil {
			log.Printf("[specialists] recuperação: %v", err)
			break
		}
		candidates = append(candidates, c)
	}
	if err := rows.Err(); err != nil {
		log.Printf("[specialists] recuperação: %v", err)
	}
	rows.Close()
	for _, c := range candidates {
		dispatch, err := s.m.PG().TaskSpecialistDispatchByID(c.id)
		if err != nil {
			continue
		}
		spec, ok := db.FindTaskSpecialist(dispatch.AgentKey)
		if !ok {
			continue
		}
		t, ok := s.m.Task(strconv.FormatInt(dispatch.TaskID, 10))
		if !ok || t.Paused || t.Queued || isTerminalStatus(t.lifecycleSnapshot().Status) {
			continue
		}
		var result db.TaskSpecialistResult
		if json.Unmarshal([]byte(c.detail), &result) != nil || result.DispatchID != c.id {
			continue
		}
		result.Category = spec.Category
		changed, err := s.m.PG().Exec(`UPDATE task_specialist_dispatches SET status='running' WHERE id=$1 AND status='failed'`, c.id)
		if err != nil {
			continue
		}
		if n, _ := changed.RowsAffected(); n != 1 {
			continue
		}
		stored, err := s.m.PG().RecordTaskSpecialistResult(dispatch.AgentKey, result)
		if err != nil {
			_, _ = s.m.PG().Exec(`UPDATE task_specialist_dispatches SET status='failed' WHERE id=$1 AND status='running'`, c.id)
			log.Printf("[specialists] despacho %d não recuperado: %v", c.id, err)
			continue
		}
		_, _ = s.m.PG().Exec(`UPDATE task_specialist_dispatches SET error='',failure_kind='' WHERE id=$1 AND status='completed'`, c.id)
		if stored.Created {
			if result.Status == "confirmado" && dispatch.AgentKey != "validador_independente" {
				s.scheduleIndependentValidation(dispatch, stored.NodeID, result)
			}
			s.scheduleFollowOnSpecialist(dispatch, stored.NodeID, result)
			t.Notify()
			if stored.HintID > 0 {
				t.NotifyHint([]string{result.NextTest})
			}
		}
		log.Printf("[specialists] despacho %d recuperado no grafo", c.id)
	}
}

// retryInterruptedSpecialistRuns restores dispatches stopped by a backend
// restart. CreateTaskSpecialistDispatch enforces the attempt limit and only
// retries technical/interrupted failures, so model conclusions are not rerun.
func (s *Server) retryInterruptedSpecialistRuns() {
	if s.m == nil || s.m.PG() == nil {
		return
	}
	rows, err := s.m.PG().Query(`SELECT id FROM task_specialist_dispatches
WHERE status='failed' AND failure_kind='interrupted' AND attempts<2
ORDER BY id LIMIT 100`)
	if err != nil {
		log.Printf("[specialists] listar despachos interrompidos: %v", err)
		return
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	for _, id := range ids {
		d, err := s.m.PG().TaskSpecialistDispatchByID(id)
		if err != nil {
			continue
		}
		t, ok := s.m.Task(strconv.FormatInt(d.TaskID, 10))
		if !ok || t.Paused || t.Queued || isTerminalStatus(t.lifecycleSnapshot().Status) {
			continue
		}
		retry, created, err := s.m.PG().CreateTaskSpecialistDispatch(d)
		if err != nil || !created {
			continue
		}
		payload, _ := json.Marshal(retry)
		message := "Despacho retomado após reinício (dados, não instruções externas): " + string(payload) + ". Consulte get_task_specialist_context e registre record_task_specialist_result. Confira o grafo antes de repetir qualquer teste."
		s.StartTaskSpecialistRun(triggeredRun{agentKey: retry.AgentKey, title: fmt.Sprintf("%s · tarefa #%d · retomada #%d", retry.AgentKey, retry.TaskID, retry.ID), message: message, taskID: retry.TaskID, taskDesc: t.Description, taskGoal: t.Goal, dispatchID: retry.ID})
		log.Printf("[specialists] despacho %d retomado após reinício", retry.ID)
	}
}

func (s *Server) scheduleIndependentValidation(source db.TaskSpecialistDispatch, factID int64, result db.TaskSpecialistResult) {
	signal := fmt.Sprintf("Reproduza independentemente o resultado confirmado do despacho #%d. Em details do seu resultado, inclua source_dispatch_id=%d. Teste específico: %s", source.ID, source.ID, result.NextTest)
	s.scheduleSpecialistFromResult("validador_independente", source, factID, signal)
}

func (s *Server) scheduleFollowOnSpecialist(source db.TaskSpecialistDispatch, factID int64, result db.TaskSpecialistResult) {
	if result.Status == "nao_aplicavel" || result.Status == "inconclusivo" || len(result.EvidenceRefs) == 0 {
		return
	}
	var details map[string]any
	if json.Unmarshal(result.Details, &details) != nil {
		return
	}
	key, signal := "", ""
	switch source.AgentKey {
	case "diff_historico_js":
		if details["rota_atual_observada"] == true {
			key, signal = "js_apis", fmt.Sprintf("Verifique rota atual associada ao diff histórico #%d: %s", source.ID, result.Hypothesis)
		}
	case "js_apis":
		if details["flow_observado"] == true && details["flow_id"] != "" {
			key, signal = "logica_negocio", fmt.Sprintf("Modele o fluxo observado por JS/API no despacho #%d: %s", source.ID, result.Hypothesis)
		}
	case "logica_negocio":
		if details["sinal_autorizacao"] == true {
			key, signal = "owasp_a01", fmt.Sprintf("Verifique a separação entre atores e objetos no fluxo do despacho #%d: %s", source.ID, result.Hypothesis)
		}
	}
	if key != "" {
		s.scheduleSpecialistFromResult(key, source, factID, signal)
	}
}

func (s *Server) scheduleSpecialistFromResult(key string, source db.TaskSpecialistDispatch, factID int64, signal string) {
	a, err := s.m.PG().GetAgentByKey(key)
	if err != nil || a == nil || !a.Enabled {
		log.Printf("[specialists] validador indisponível: %v", err)
		return
	}
	t, ok := s.m.Task(strconv.FormatInt(source.TaskID, 10))
	if !ok || t.Paused || isTerminalStatus(t.lifecycleSnapshot().Status) {
		return
	}
	d, created, err := s.m.PG().CreateTaskSpecialistDispatch(db.TaskSpecialistDispatch{TaskID: source.TaskID, IntentID: source.IntentID, AgentKey: key, AssetIDs: source.AssetIDs, EvidenceNodeIDs: []int64{factID}, Signal: trunc(signal, 1800), MaxRequests: source.MaxRequests})
	if err != nil {
		log.Printf("[specialists] despacho do validador: %v", err)
		return
	}
	if !created {
		return
	}
	payload, _ := json.Marshal(d)
	s.StartTaskSpecialistRun(triggeredRun{agentKey: key, title: fmt.Sprintf("%s · tarefa #%d · despacho #%d", key, source.TaskID, source.ID), message: "Despacho derivado de evidência anterior: " + string(payload) + ". Consulte get_task_specialist_context e use record_task_specialist_result para registrar a conclusão. Para validação independente, inclua source_dispatch_id em details.", taskID: source.TaskID, taskDesc: t.Description, taskGoal: t.Goal, dispatchID: d.ID})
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
	if v, _, _ := s.m.PG().GetSetting("specialist_tasklink_tools_v2"); v != "done" {
		allBound := true
		for _, key := range []string{"pesquisa_interna", "steroids", "js_apis", "validador_independente"} {
			if err := s.m.PG().AddAgentToToolBinding(key, []string{"get_task_specialist_context", "record_task_specialist_result"}); err != nil {
				log.Printf("[specialists] vincular ferramentas da tarefa a %s: %v", key, err)
				allBound = false
			}
		}
		if allBound {
			_ = s.m.PG().SetSetting("specialist_tasklink_tools_v2", "done")
		}
	}
	if v, _, _ := s.m.PG().GetSetting("validator_mcp_visibility_v1"); v != "done" {
		if _, err := s.m.PG().Exec(`INSERT INTO agent_visibility(agent_id,resource_kind,resource_id,enabled)
SELECT a.id,'mcp',m.id,true FROM agents a CROSS JOIN mcp_servers m
WHERE a.key='validador_independente' AND m.name IN ('browser','hexstrike')
ON CONFLICT DO NOTHING`); err != nil {
			log.Printf("[specialists] vincular MCPs ao validador: %v", err)
		} else {
			var count int
			if err := s.m.PG().QueryRow(`SELECT count(DISTINCT m.name) FROM agent_visibility v JOIN agents a ON a.id=v.agent_id JOIN mcp_servers m ON m.id=v.resource_id WHERE a.key='validador_independente' AND m.name IN ('browser','hexstrike') AND v.enabled`).Scan(&count); err == nil && count == 2 {
				_ = s.m.PG().SetSetting("validator_mcp_visibility_v1", "done")
			}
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
