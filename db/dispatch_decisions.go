package db

import (
	"time"
	"unicode/utf8"
)

// DispatchDecision is one entry in a task's dispatch decision log: a record of
// when the system considered engaging a task specialist and what it decided.
// Unlike TaskSpecialistDispatch (which only exists once a dispatch is created),
// this captures the decisions that did NOT create a dispatch -- rejected,
// skipped, duplicate or merely suggested -- and the reason, so an operator can
// see why specialists are or are not being engaged on a task.
type DispatchDecision struct {
	ID         int64     `json:"decision_id"`
	TaskID     int64     `json:"task_id"`
	AgentKey   string    `json:"agent_key"`
	IntentID   int64     `json:"intent_id"`
	Signal     string    `json:"signal"`
	Outcome    string    `json:"outcome"`
	Reason     string    `json:"reason"`
	Source     string    `json:"source"`
	DispatchID int64     `json:"dispatch_id"`
	CreatedAt  time.Time `json:"created_at"`
}

// clampDecisionText trims s to at most max bytes without splitting a UTF-8 rune,
// so a truncated error message or signal is still valid text for Postgres.
func clampDecisionText(s string, max int) string {
	if len(s) <= max {
		return s
	}
	for max > 0 && !utf8.RuneStart(s[max]) {
		max--
	}
	return s[:max]
}

// RecordDispatchDecision appends a decision-log row. It is best-effort: callers
// log and ignore the error so the dispatch path is never broken by logging.
func (d *DB) RecordDispatchDecision(in DispatchDecision) error {
	if in.TaskID <= 0 {
		return nil
	}
	in.AgentKey = clampDecisionText(in.AgentKey, 120)
	in.Signal = clampDecisionText(in.Signal, 2000)
	in.Outcome = clampDecisionText(in.Outcome, 40)
	in.Reason = clampDecisionText(in.Reason, 2000)
	in.Source = clampDecisionText(in.Source, 40)
	_, err := d.Exec(`INSERT INTO dispatch_decisions(task_id,agent_key,intent_id,signal,outcome,reason,source,dispatch_id)
VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, in.TaskID, in.AgentKey, in.IntentID, in.Signal, in.Outcome, in.Reason, in.Source, in.DispatchID)
	return err
}

// ListDispatchDecisions returns the most recent decision-log rows for a task,
// newest first.
func (d *DB) ListDispatchDecisions(taskID int64) ([]DispatchDecision, error) {
	rows, err := d.Query(`SELECT id,task_id,agent_key,intent_id,signal,outcome,reason,source,dispatch_id,created_at
FROM dispatch_decisions WHERE task_id=$1 ORDER BY created_at DESC, id DESC LIMIT 200`, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DispatchDecision{}
	for rows.Next() {
		var v DispatchDecision
		if err := rows.Scan(&v.ID, &v.TaskID, &v.AgentKey, &v.IntentID, &v.Signal, &v.Outcome, &v.Reason, &v.Source, &v.DispatchID, &v.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
