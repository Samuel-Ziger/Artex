package db

import (
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
)

type TaskSpecialistDispatch struct {
	ID              int64   `json:"dispatch_id"`
	TaskID          int64   `json:"task_id"`
	IntentID        int64   `json:"intent_id"`
	AgentKey        string  `json:"agent_key"`
	AssetIDs        []int64 `json:"asset_ids"`
	EvidenceNodeIDs []int64 `json:"evidence_node_ids"`
	Signal          string  `json:"signal"`
	MaxRequests     int     `json:"max_requests"`
	RequestsUsed    int     `json:"requests_used"`
	ToolCalls       int     `json:"tool_calls"`
	Status          string  `json:"status"`
	ResultNodeID    *int64  `json:"result_node_id,omitempty"`
	ConversationID  *int64  `json:"conversation_id,omitempty"`
	Attempts        int     `json:"attempts"`
	FailureKind     string  `json:"failure_kind,omitempty"`
	Error           string  `json:"error,omitempty"`
}

type TaskSpecialistResult struct {
	DispatchID   int64           `json:"dispatch_id"`
	Category     string          `json:"categoria"`
	Hypothesis   string          `json:"hipotese"`
	Control      string          `json:"controle"`
	Variation    string          `json:"variacao"`
	Expected     string          `json:"resultado_esperado"`
	Observed     string          `json:"resultado_observado"`
	Impact       string          `json:"impacto"`
	EvidenceRefs []string        `json:"evidence_refs"`
	Status       string          `json:"status"`
	NextTest     string          `json:"proximo_teste"`
	Details      json.RawMessage `json:"details"`
}

type RecordedTaskSpecialistResult struct {
	NodeID  int64 `json:"node_id"`
	HintID  int64 `json:"hint_id,omitempty"`
	Created bool  `json:"created"`
}

// ActiveTaskSpecialistDispatches counts work that has not returned to the graph.
func (d *DB) ActiveTaskSpecialistDispatches(taskID int64) (int, error) {
	var count int
	err := d.QueryRow(`SELECT count(*) FROM task_specialist_dispatches WHERE task_id=$1 AND status IN ('pending','running')`, taskID).Scan(&count)
	return count, err
}

func (d *DB) ListTaskSpecialistDispatches(taskID int64) ([]TaskSpecialistDispatch, error) {
	rows, err := d.Query(`SELECT id FROM task_specialist_dispatches WHERE task_id=$1 ORDER BY created_at DESC LIMIT 100`, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]TaskSpecialistDispatch, 0, len(ids))
	for _, id := range ids {
		v, err := d.TaskSpecialistDispatchByID(id)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

// RequireIndependentSpecialistValidation blocks reporting a specialist's
// confirmed hypothesis from the same intent or its graph descendants until a
// second agent has independently confirmed that exact source dispatch.
func (d *DB) RequireIndependentSpecialistValidation(taskID, intentID int64) error {
	if taskID <= 0 || intentID <= 0 {
		return nil
	}
	var sourceID int64
	err := d.QueryRow(`WITH RECURSIVE upstream(id) AS (
  SELECT $2::bigint
  UNION
  SELECT e.src_id FROM exploration_edges e JOIN upstream u ON u.id=e.dst_id
  JOIN tasks t ON t.exploration_id=e.exploration_id AND t.id=$1
  WHERE e.rel='derived_from'
), source AS (
  SELECT d.id,r.node_id FROM task_specialist_dispatches d
  JOIN task_specialist_results r ON r.dispatch_id=d.id
  JOIN tasks t ON t.id=d.task_id
  WHERE d.task_id=$1 AND d.agent_key NOT IN ('validador_independente','pesquisa_interna','steroids','diff_historico_js','negocio_publico','governanca','revisor_gravidade','cvss','deteccao_sistemas_legados')
    AND r.result->>'status'='confirmado'
    AND (d.intent_id IN (SELECT id FROM upstream)
      OR r.node_id IN (SELECT id FROM upstream)
      OR EXISTS (SELECT 1 FROM exploration_edges e WHERE e.exploration_id=t.exploration_id
        AND e.src_id IN (SELECT id FROM upstream) AND e.dst_id=r.node_id AND e.rel='derived_from'))
)
SELECT s.id FROM source s WHERE NOT EXISTS (
  SELECT 1 FROM task_specialist_results vr
  JOIN task_specialist_dispatches vd ON vd.id=vr.dispatch_id
  WHERE vd.task_id=$1 AND vd.agent_key='validador_independente'
    AND vr.result->>'status'='confirmado'
    AND vr.result->'details'->>'source_dispatch_id'=s.id::text
) LIMIT 1`, taskID, intentID).Scan(&sourceID)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	return fmt.Errorf("o resultado do especialista #%d aguarda reprodução independente antes de report_finding", sourceID)
}

func (d *DB) StartTaskSpecialistDispatch(id, conversationID int64) error {
	r, err := d.Exec(`UPDATE task_specialist_dispatches SET status='running',conversation_id=$2,attempts=attempts+1,started_at=now(),updated_at=now(),error='',failure_kind='' WHERE id=$1 AND status='pending'`, id, conversationID)
	if err != nil {
		return err
	}
	n, err := r.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return errors.New("despacho indisponível")
	}
	return nil
}

func (d *DB) ConversationHasToolUse(id int64) (bool, error) {
	var used bool
	err := d.QueryRow(`SELECT EXISTS(SELECT 1 FROM conversation_activities WHERE conversation_id=$1 AND kind='tool_use')`, id).Scan(&used)
	return used, err
}

func (d *DB) SpecialistRunTurnBudget(conversationID int64) (int, error) {
	var n int
	err := d.QueryRow(`SELECT max_requests FROM task_specialist_dispatches WHERE conversation_id=$1 ORDER BY id DESC LIMIT 1`, conversationID).Scan(&n)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	return n, err
}

func (d *DB) FailTaskSpecialistDispatch(id int64, kind, reason string) error {
	if len(reason) > 2000 {
		reason = reason[:2000]
	}
	_, err := d.Exec(`UPDATE task_specialist_dispatches SET status='failed',failure_kind=$2,error=$3,finished_at=now(),updated_at=now() WHERE id=$1 AND status IN ('pending','running')`, id, kind, reason)
	return err
}

func (d *DB) RecoverTaskSpecialistDispatches() error {
	_, err := d.Exec(`UPDATE task_specialist_dispatches SET status='failed',failure_kind='interrupted',error='execução interrompida pelo reinício do ARTEX',finished_at=now(),updated_at=now() WHERE status IN ('pending','running')`)
	return err
}

func (s *ExplorationStore) RequireIndependentSpecialistValidation(taskID, intentID int64) error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.RequireIndependentSpecialistValidation(taskID, intentID)
}

func taskSpecialistHash(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return fmt.Sprintf("%x", sum)
}

func uniquePositiveIDs(ids []int64, max int) ([]int64, error) {
	if len(ids) > max {
		return nil, fmt.Errorf("limite de %d IDs excedido", max)
	}
	seen := map[int64]bool{}
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id <= 0 {
			return nil, errors.New("ID inválido")
		}
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out, nil
}

// CreateTaskSpecialistDispatch validates the task, intent, assets and evidence
// before scheduling a chat run. Repeated identical signals return the same row.
func (d *DB) CreateTaskSpecialistDispatch(in TaskSpecialistDispatch) (TaskSpecialistDispatch, bool, error) {
	if _, ok := FindTaskSpecialist(in.AgentKey); !ok {
		return in, false, errors.New("especialista desconhecido")
	}
	in.Signal = strings.TrimSpace(in.Signal)
	if in.TaskID <= 0 || in.IntentID <= 0 || in.Signal == "" || len(in.Signal) > 2000 {
		return in, false, errors.New("tarefa, intenção e sinal são obrigatórios")
	}
	var err error
	in.AssetIDs, err = uniquePositiveIDs(in.AssetIDs, 20)
	if err != nil || len(in.AssetIDs) == 0 {
		return in, false, errors.New("informe de 1 a 20 ativos válidos")
	}
	in.EvidenceNodeIDs, err = uniquePositiveIDs(in.EvidenceNodeIDs, 30)
	if err != nil {
		return in, false, err
	}
	if in.MaxRequests <= 0 {
		in.MaxRequests = 12
	}
	if in.MaxRequests > 50 {
		return in, false, errors.New("max_requests não pode superar 50")
	}
	var expID int64
	err = d.QueryRow(`SELECT exploration_id FROM tasks WHERE id=$1 AND deleted_at IS NULL AND NOT paused AND NOT queued AND status NOT IN ('done','failed','timeout')`, in.TaskID).Scan(&expID)
	if err == sql.ErrNoRows {
		return in, false, errors.New("tarefa indisponível")
	}
	if err != nil {
		return in, false, err
	}
	var valid bool
	err = d.QueryRow(`SELECT EXISTS(SELECT 1 FROM exploration_nodes WHERE id=$1 AND exploration_id=$2 AND kind='intent' AND state<>'deleted')`, in.IntentID, expID).Scan(&valid)
	if err != nil {
		return in, false, err
	}
	if !valid {
		return in, false, errors.New("intenção fora da tarefa")
	}
	var count int
	err = d.QueryRow(`SELECT count(*) FROM assets WHERE id=ANY($1::bigint[]) AND $2=ANY(task_ids)`, in.AssetIDs, in.TaskID).Scan(&count)
	if err != nil {
		return in, false, err
	}
	if count != len(in.AssetIDs) {
		return in, false, errors.New("ativo fora da tarefa")
	}
	if hits, err := d.Assets().CheckAssetsIntercept(in.TaskID, in.AssetIDs); err != nil {
		return in, false, err
	} else if len(hits) > 0 {
		return in, false, errors.New("ativo bloqueado pelas regras de escopo")
	}
	if len(in.EvidenceNodeIDs) > 0 {
		err = d.QueryRow(`SELECT count(*) FROM exploration_nodes WHERE id=ANY($1::bigint[]) AND exploration_id=$2`, in.EvidenceNodeIDs, expID).Scan(&count)
		if err != nil {
			return in, false, err
		}
		if count != len(in.EvidenceNodeIDs) {
			return in, false, errors.New("evidência fora da tarefa")
		}
	}
	fingerprint := taskSpecialistHash(in.AgentKey, fmt.Sprint(in.AssetIDs), strings.ToLower(in.Signal))
	err = d.QueryRow(`INSERT INTO task_specialist_dispatches(task_id,intent_id,agent_key,asset_ids,evidence_node_ids,signal,fingerprint,max_requests)
VALUES($1,$2,$3,$4,$5,$6,$7,$8) ON CONFLICT (task_id,intent_id,agent_key,fingerprint) DO UPDATE SET status='pending',error='',failure_kind='',finished_at=NULL,updated_at=now() WHERE task_specialist_dispatches.status='failed' AND task_specialist_dispatches.attempts<2 AND task_specialist_dispatches.failure_kind IN ('technical','interrupted') RETURNING id`,
		in.TaskID, in.IntentID, in.AgentKey, in.AssetIDs, in.EvidenceNodeIDs, in.Signal, fingerprint, in.MaxRequests).Scan(&in.ID)
	if err == nil {
		in.Status = "pending"
		return in, true, nil
	}
	if err != sql.ErrNoRows {
		return in, false, err
	}
	err = d.QueryRow(`SELECT id,status,result_node_id,conversation_id,attempts,failure_kind,error FROM task_specialist_dispatches
WHERE task_id=$1 AND intent_id=$2 AND agent_key=$3 AND fingerprint=$4`, in.TaskID, in.IntentID, in.AgentKey, fingerprint).Scan(&in.ID, &in.Status, &in.ResultNodeID, &in.ConversationID, &in.Attempts, &in.FailureKind, &in.Error)
	return in, false, err
}

func (d *DB) TaskSpecialistDispatchByID(id int64) (TaskSpecialistDispatch, error) {
	var out TaskSpecialistDispatch
	var assetsJSON, evidenceJSON string
	err := d.QueryRow(`SELECT d.id,d.task_id,d.intent_id,d.agent_key,array_to_json(d.asset_ids)::text,array_to_json(d.evidence_node_ids)::text,d.signal,d.max_requests,d.requests_used,d.status,d.result_node_id,d.conversation_id,d.attempts,d.failure_kind,d.error,(SELECT count(*) FROM conversation_activities ca WHERE ca.conversation_id=d.conversation_id AND ca.kind='tool_use')
FROM task_specialist_dispatches d WHERE d.id=$1`, id).Scan(&out.ID, &out.TaskID, &out.IntentID, &out.AgentKey, &assetsJSON, &evidenceJSON, &out.Signal, &out.MaxRequests, &out.RequestsUsed, &out.Status, &out.ResultNodeID, &out.ConversationID, &out.Attempts, &out.FailureKind, &out.Error, &out.ToolCalls)
	if err == nil {
		err = json.Unmarshal([]byte(assetsJSON), &out.AssetIDs)
	}
	if err == nil {
		err = json.Unmarshal([]byte(evidenceJSON), &out.EvidenceNodeIDs)
	}
	return out, err
}

func specialistDedupeKey(dispatch TaskSpecialistDispatch, result TaskSpecialistResult) string {
	var details map[string]any
	_ = json.Unmarshal(result.Details, &details)
	get := func(key string) string {
		value, _ := details[key].(string)
		return strings.ToLower(strings.TrimSpace(value))
	}
	if dispatch.AgentKey == "validador_independente" {
		var details map[string]any
		_ = json.Unmarshal(result.Details, &details)
		return taskSpecialistHash(dispatch.AgentKey, fmt.Sprint(details["source_dispatch_id"]), strings.ToLower(strings.TrimSpace(result.Hypothesis)))
	}
	if !SpecialistCanConfirmVulnerability(dispatch.AgentKey) {
		return taskSpecialistHash(dispatch.AgentKey, fmt.Sprint(dispatch.IntentID), strings.ToLower(strings.TrimSpace(result.Hypothesis)))
	}
	if dispatch.AgentKey == "logica_negocio" && get("flow_id") != "" && get("regra_esperada") != "" {
		return taskSpecialistHash(dispatch.AgentKey, get("flow_id"), get("regra_esperada"))
	}
	if dispatch.AgentKey == "diff_historico_js" && get("rota_normalizada") != "" {
		return taskSpecialistHash(dispatch.AgentKey, get("ativo"), get("rota_normalizada"), get("tipo_mudanca"))
	}
	return taskSpecialistHash(dispatch.AgentKey, strings.ToLower(strings.TrimSpace(result.Hypothesis)), fmt.Sprint(dispatch.AssetIDs))
}

func (d *DB) RecordTaskSpecialistResult(agentKey string, result TaskSpecialistResult) (RecordedTaskSpecialistResult, error) {
	out := RecordedTaskSpecialistResult{}
	if result.DispatchID <= 0 {
		return out, errors.New("dispatch_id obrigatório")
	}
	spec, ok := FindTaskSpecialist(agentKey)
	if !ok {
		return out, errors.New("agente não é especialista de tarefa")
	}
	if result.Category != spec.Category {
		return out, errors.New("categoria diferente do especialista")
	}
	switch result.Status {
	case "confirmado", "inferido", "inconclusivo", "nao_aplicavel":
	default:
		return out, errors.New("status inválido")
	}
	if strings.TrimSpace(result.Hypothesis) == "" || strings.TrimSpace(result.Observed) == "" {
		return out, errors.New("hipótese e resultado observado são obrigatórios")
	}
	if len(result.Hypothesis) > 2000 || len(result.Control) > 4000 || len(result.Variation) > 4000 || len(result.Expected) > 4000 || len(result.Observed) > 8000 || len(result.Impact) > 4000 || len(result.NextTest) > 4000 || len(result.Details) > 32768 {
		return out, errors.New("resultado excede o limite de tamanho")
	}
	if len(result.EvidenceRefs) > 30 {
		return out, errors.New("evidence_refs excede o limite")
	}
	for _, ref := range result.EvidenceRefs {
		if len(ref) > 512 {
			return out, errors.New("referência de evidência muito longa")
		}
	}
	if result.Status == "confirmado" && (len(result.EvidenceRefs) == 0 || strings.TrimSpace(result.Control) == "" || strings.TrimSpace(result.Expected) == "") {
		return out, errors.New("confirmação exige controle, resultado esperado e evidência")
	}
	if result.Status == "confirmado" && SpecialistCanConfirmVulnerability(agentKey) && strings.TrimSpace(result.NextTest) == "" {
		return out, errors.New("confirmação exige próximo teste para validação independente")
	}
	if len(result.Details) == 0 {
		result.Details = json.RawMessage(`{}`)
	}
	var details map[string]any
	if json.Unmarshal(result.Details, &details) != nil || details == nil {
		return out, errors.New("details deve ser objeto JSON")
	}
	if agentKey == "validador_independente" && result.Status == "confirmado" {
		for _, key := range []string{"estado_antes", "estado_depois", "acoes", "evidencias"} {
			if details[key] == nil {
				return out, fmt.Errorf("validação confirmada exige details.%s", key)
			}
		}
	}
	tx, err := d.Begin()
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	var dispatch TaskSpecialistDispatch
	var expID int64
	var assetsJSON string
	err = tx.QueryRow(`SELECT d.id,d.task_id,d.intent_id,d.agent_key,array_to_json(d.asset_ids)::text,d.status,d.result_node_id,t.exploration_id
FROM task_specialist_dispatches d JOIN tasks t ON t.id=d.task_id WHERE d.id=$1 FOR UPDATE OF d`, result.DispatchID).
		Scan(&dispatch.ID, &dispatch.TaskID, &dispatch.IntentID, &dispatch.AgentKey, &assetsJSON, &dispatch.Status, &dispatch.ResultNodeID, &expID)
	if err != nil {
		return out, err
	}
	if err = json.Unmarshal([]byte(assetsJSON), &dispatch.AssetIDs); err != nil {
		return out, err
	}
	if dispatch.AgentKey != agentKey {
		return out, errors.New("despacho pertence a outro especialista")
	}
	if dispatch.Status != "running" && dispatch.Status != "completed" {
		return out, errors.New("despacho não está em execução")
	}
	var sourceNodeID int64
	if agentKey == "validador_independente" {
		v, ok := details["source_dispatch_id"].(float64)
		if !ok || v <= 0 || v != float64(int64(v)) {
			return out, errors.New("validador exige details.source_dispatch_id")
		}
		err = tx.QueryRow(`SELECT r.node_id FROM task_specialist_results r JOIN task_specialist_dispatches d ON d.id=r.dispatch_id WHERE d.id=$1 AND d.task_id=$2 AND d.intent_id=$3 AND d.agent_key<>'validador_independente' AND r.result->>'status'='confirmado'`, int64(v), dispatch.TaskID, dispatch.IntentID).Scan(&sourceNodeID)
		if err == sql.ErrNoRows {
			return out, errors.New("resultado de origem confirmado não encontrado")
		}
		if err != nil {
			return out, err
		}
	}
	if dispatch.Status == "completed" {
		if dispatch.ResultNodeID != nil {
			out.NodeID = *dispatch.ResultNodeID
		}
		return out, nil
	}
	key := specialistDedupeKey(dispatch, result)
	if _, err = tx.Exec(`SELECT pg_advisory_xact_lock(hashtext($1))`, key); err != nil {
		return out, err
	}
	err = tx.QueryRow(`SELECT node_id FROM task_specialist_results WHERE task_id=$1 AND dedupe_key=$2`, dispatch.TaskID, key).Scan(&out.NodeID)
	if err != nil && err != sql.ErrNoRows {
		return out, err
	}
	if err == sql.ErrNoRows {
		payload, _ := json.Marshal(map[string]any{"summary": result.Hypothesis, "specialist": agentKey, "category": result.Category, "status": result.Status, "control": result.Control, "variation": result.Variation, "expected": result.Expected, "observed": result.Observed, "impact": result.Impact, "evidence_refs": result.EvidenceRefs, "details": details, "task_id": dispatch.TaskID, "intent_id": dispatch.IntentID, "dispatch_id": dispatch.ID})
		err = tx.QueryRow(`INSERT INTO exploration_nodes(exploration_id,kind,payload,priority,state,origin) VALUES($1,'fact',$2,0,'confirmed',$3) RETURNING id`, expID, payload, agentKey).Scan(&out.NodeID)
		if err != nil {
			return out, err
		}
		for _, assetID := range dispatch.AssetIDs {
			if _, err = tx.Exec(`INSERT INTO exploration_anchors(node_id,asset_id) VALUES($1,$2) ON CONFLICT DO NOTHING`, out.NodeID, assetID); err != nil {
				return out, err
			}
		}
		if _, err = tx.Exec(`INSERT INTO exploration_edges(exploration_id,src_id,rel,dst_id) VALUES($1,$2,$3,$4) ON CONFLICT DO NOTHING`, expID, dispatch.IntentID, RelYields, out.NodeID); err != nil {
			return out, err
		}
		if sourceNodeID > 0 {
			if _, err = tx.Exec(`INSERT INTO exploration_edges(exploration_id,src_id,rel,dst_id) VALUES($1,$2,$3,$4) ON CONFLICT DO NOTHING`, expID, out.NodeID, RelDerivedFrom, sourceNodeID); err != nil {
				return out, err
			}
		}
		resultJSON, _ := json.Marshal(result)
		if _, err = tx.Exec(`INSERT INTO task_specialist_results(dispatch_id,task_id,dedupe_key,node_id,result) VALUES($1,$2,$3,$4,$5)`, dispatch.ID, dispatch.TaskID, key, out.NodeID, resultJSON); err != nil {
			return out, err
		}
		out.Created = true
		if strings.TrimSpace(result.NextTest) != "" && result.Status != "nao_aplicavel" {
			hint, _ := json.Marshal(map[string]any{"text": result.NextTest, "specialist": agentKey, "source_fact_id": out.NodeID, "task_id": dispatch.TaskID, "intent_id": dispatch.IntentID, "asset_ids": dispatch.AssetIDs})
			if err = tx.QueryRow(`INSERT INTO exploration_nodes(exploration_id,kind,payload,priority,state,origin) VALUES($1,'hint',$2,0,'active',$3) RETURNING id`, expID, hint, agentKey).Scan(&out.HintID); err != nil {
				return out, err
			}
			for _, assetID := range dispatch.AssetIDs {
				if _, err = tx.Exec(`INSERT INTO exploration_anchors(node_id,asset_id) VALUES($1,$2) ON CONFLICT DO NOTHING`, out.HintID, assetID); err != nil {
					return out, err
				}
			}
			if _, err = tx.Exec(`INSERT INTO exploration_edges(exploration_id,src_id,rel,dst_id) VALUES($1,$2,$3,$4) ON CONFLICT DO NOTHING`, expID, out.HintID, RelDerivedFrom, out.NodeID); err != nil {
				return out, err
			}
		}
	}
	_, err = tx.Exec(`UPDATE task_specialist_dispatches SET status='completed',result_node_id=$2,finished_at=now(),updated_at=now() WHERE id=$1`, dispatch.ID, out.NodeID)
	if err != nil {
		return out, err
	}
	return out, tx.Commit()
}
