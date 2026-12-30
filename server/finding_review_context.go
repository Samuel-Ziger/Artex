package server

import (
	"context"
	"encoding/json"

	"github.com/BaaRai/NeuroArtex/agent"
	actool "github.com/Autumn-27/norma/tool"
)

// The reporter receives analysis for the intent that yielded this finding.
func (s *Server) getFindingReviewContext(ctx context.Context, raw json.RawMessage) (actool.Result, error) {
	run := agent.RunInfoFrom(ctx)
	if run.AgentKey != "reporter" {
		return actool.Errorf("leitura reservada ao relatório"), nil
	}
	var input struct {
		FindingID int64 `json:"finding_id"`
	}
	if json.Unmarshal(raw, &input) != nil || input.FindingID <= 0 {
		return actool.Errorf("finding_id inválido"), nil
	}
	f, err := s.m.PG().GetFinding(input.FindingID)
	if err != nil || f == nil || f.TaskID == nil {
		return actool.Errorf("achado não encontrado"), nil
	}
	if run.TaskID != *f.TaskID {
		return actool.Errorf("achado fora da tarefa"), nil
	}
	rows, err := s.m.PG().Query(`SELECT d.id,d.agent_key,d.status,COALESCE(r.result,'{}'::jsonb)
FROM task_specialist_dispatches d LEFT JOIN task_specialist_results r ON r.dispatch_id=d.id
WHERE d.task_id=$1 AND d.intent_id IN (
 SELECT e.src_id FROM exploration_edges e JOIN tasks t ON t.exploration_id=e.exploration_id
 WHERE t.id=$1 AND e.dst_id=$2 AND e.rel='yields'
) AND d.agent_key IN ('negocio_publico','revisor_gravidade','cvss','governanca','validador_independente')
ORDER BY d.id DESC LIMIT 20`, *f.TaskID, f.NodeID)
	if err != nil {
		return actool.Errorf("análises indisponíveis"), nil
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id int64
		var key, status string
		var result []byte
		if err := rows.Scan(&id, &key, &status, &result); err != nil {
			return actool.Errorf("análises indisponíveis"), nil
		}
		items = append(items, map[string]any{"dispatch_id": id, "agent_key": key, "status": status, "result": json.RawMessage(result)})
	}
	if rows.Err() != nil {
		return actool.Errorf("análises indisponíveis"), nil
	}
	return jsonResult(map[string]any{"finding_id": input.FindingID, "task_id": *f.TaskID, "analyses": items})
}
