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
	Status          string  `json:"status"`
	ResultNodeID    *int64  `json:"result_node_id,omitempty"`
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
VALUES($1,$2,$3,$4,$5,$6,$7,$8) ON CONFLICT DO NOTHING RETURNING id`,
		in.TaskID, in.IntentID, in.AgentKey, in.AssetIDs, in.EvidenceNodeIDs, in.Signal, fingerprint, in.MaxRequests).Scan(&in.ID)
	if err == nil {
		in.Status = "pending"
		return in, true, nil
	}
	if err != sql.ErrNoRows {
		return in, false, err
	}
	err = d.QueryRow(`SELECT id,status,result_node_id FROM task_specialist_dispatches
WHERE task_id=$1 AND intent_id=$2 AND agent_key=$3 AND fingerprint=$4`, in.TaskID, in.IntentID, in.AgentKey, fingerprint).Scan(&in.ID, &in.Status, &in.ResultNodeID)
	return in, false, err
}

func (d *DB) TaskSpecialistDispatchByID(id int64) (TaskSpecialistDispatch, error) {
	var out TaskSpecialistDispatch
	var assetsJSON, evidenceJSON string
	err := d.QueryRow(`SELECT id,task_id,intent_id,agent_key,array_to_json(asset_ids)::text,array_to_json(evidence_node_ids)::text,signal,max_requests,status,result_node_id
FROM task_specialist_dispatches WHERE id=$1`, id).Scan(&out.ID, &out.TaskID, &out.IntentID, &out.AgentKey, &assetsJSON, &evidenceJSON, &out.Signal, &out.MaxRequests, &out.Status, &out.ResultNodeID)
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
	if result.Status == "confirmado" && strings.TrimSpace(result.NextTest) == "" {
		return out, errors.New("confirmação exige próximo teste para validação independente")
	}
	if len(result.Details) == 0 {
		result.Details = json.RawMessage(`{}`)
	}
	var details map[string]any
	if json.Unmarshal(result.Details, &details) != nil || details == nil {
		return out, errors.New("details deve ser objeto JSON")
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
	_, err = tx.Exec(`UPDATE task_specialist_dispatches SET status='completed',result_node_id=$2,updated_at=now() WHERE id=$1`, dispatch.ID, out.NodeID)
	if err != nil {
		return out, err
	}
	return out, tx.Commit()
}
