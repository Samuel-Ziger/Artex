package server

import (
	"fmt"
	"log"
	"strconv"

	"github.com/BaaRai/NeuroArtex/db"
)

// Once all four advisory specialists have returned for the same intent, ask
// the reporter to incorporate their completed analysis into each linked report.
func (s *Server) scheduleReportReviewRefresh(source db.TaskSpecialistDispatch) {
	switch source.AgentKey {
	case "negocio_publico", "revisor_gravidade", "cvss", "governanca":
	default:
		return
	}
	var total, complete int
	err := s.m.PG().QueryRow(`WITH latest AS (
 SELECT DISTINCT ON (agent_key) agent_key,status FROM task_specialist_dispatches
 WHERE task_id=$1 AND intent_id=$2 AND agent_key IN ('negocio_publico','revisor_gravidade','cvss','governanca')
 ORDER BY agent_key,id DESC
) SELECT count(*),count(*) FILTER(WHERE status='completed') FROM latest`, source.TaskID, source.IntentID).Scan(&total, &complete)
	if err != nil || total != 4 || complete != 4 {
		return
	}
	task, ok := s.m.Task(strconv.FormatInt(source.TaskID, 10))
	if !ok || task.Paused || isTerminalStatus(task.lifecycleSnapshot().Status) {
		return
	}
	rows, err := s.m.PG().Query(`SELECT f.id FROM findings f JOIN tasks t ON t.id=f.task_id
JOIN exploration_edges e ON e.exploration_id=t.exploration_id AND e.dst_id=f.node_id AND e.rel='yields'
WHERE f.task_id=$1 AND e.src_id=$2 ORDER BY f.id`, source.TaskID, source.IntentID)
	if err != nil {
		log.Printf("[reporter] consultar achados para revisão: %v", err)
		return
	}
	var findingIDs []int64
	for rows.Next() {
		var id int64
		if rows.Scan(&id) == nil {
			findingIDs = append(findingIDs, id)
		}
	}
	rows.Close()
	for _, id := range findingIDs {
		var inserted int64
		err := s.m.PG().QueryRow(`INSERT INTO task_report_review_refreshes(task_id,intent_id,finding_id)
VALUES($1,$2,$3) ON CONFLICT DO NOTHING RETURNING finding_id`, source.TaskID, source.IntentID, id).Scan(&inserted)
		if err != nil || inserted == 0 {
			continue
		}
		message := fmt.Sprintf("As análises de contexto empresarial, revisão de gravidade, CVSS e governança da intenção #%d terminaram. Atualize apenas o relatório do finding_id=%d com get_finding_review_context; preserve a prova técnica e não crie novo achado.", source.IntentID, id)
		s.StartTaskSpecialistRun(triggeredRun{agentKey: "reporter", title: fmt.Sprintf("Revisão do relatório #%d", id), message: message, taskID: source.TaskID, taskDesc: task.Description, taskGoal: task.Goal})
	}
}
