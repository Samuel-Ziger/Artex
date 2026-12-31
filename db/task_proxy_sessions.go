package db

import (
	"database/sql"
	"errors"
	"time"
)

// ProxySession groups one human browsing run of the capture proxy. The captured
// request/response exchanges themselves live in the traffic engine (SQLite
// `exchanges`, scoped by task_id); a session only tracks the lifecycle and the
// listen address the user points their browser at. Correlate a session's
// traffic by querying the engine for the task within [StartedAt, FinishedAt].
type ProxySession struct {
	ID         int64        `json:"id"`
	TaskID     int64        `json:"task_id"`
	Label      string       `json:"label"`
	Status     string       `json:"status"` // capturing | finished | analyzing | analyzed
	ListenAddr string       `json:"listen_addr"`
	StartedAt  time.Time    `json:"started_at"`
	FinishedAt sql.NullTime `json:"finished_at"`
}

// CreateProxySession opens a capture session for a task and returns its id.
func (d *DB) CreateProxySession(taskID int64, label, listenAddr string) (int64, error) {
	if d == nil || taskID <= 0 {
		return 0, errors.New("tarefa inválida para sessão de proxy")
	}
	var id int64
	if err := d.QueryRow(`INSERT INTO task_proxy_sessions(task_id,label,listen_addr,status)
VALUES($1,$2,$3,'capturing') RETURNING id`, taskID, label, listenAddr).Scan(&id); err != nil {
		return 0, err
	}
	return id, nil
}

// SetProxySessionStatus moves a session between capturing/finished/analyzing/analyzed.
func (d *DB) SetProxySessionStatus(id int64, status string) error {
	if d == nil || id <= 0 {
		return errors.New("sessão de proxy inválida")
	}
	_, err := d.Exec(`UPDATE task_proxy_sessions SET status=$2 WHERE id=$1`, id, status)
	return err
}

// FinishProxySession marks a session finished and stamps finished_at once.
func (d *DB) FinishProxySession(id int64) error {
	if d == nil || id <= 0 {
		return errors.New("sessão de proxy inválida")
	}
	_, err := d.Exec(`UPDATE task_proxy_sessions SET status='finished', finished_at=now()
WHERE id=$1 AND finished_at IS NULL`, id)
	return err
}

func scanProxySession(scan func(...any) error) (ProxySession, error) {
	var s ProxySession
	err := scan(&s.ID, &s.TaskID, &s.Label, &s.Status, &s.ListenAddr, &s.StartedAt, &s.FinishedAt)
	return s, err
}

const proxySessionCols = `id,task_id,label,status,listen_addr,started_at,finished_at`

// ProxySession reads one session.
func (d *DB) ProxySession(id int64) (ProxySession, error) {
	if d == nil || id <= 0 {
		return ProxySession{}, errors.New("sessão de proxy inválida")
	}
	return scanProxySession(d.QueryRow(`SELECT `+proxySessionCols+` FROM task_proxy_sessions WHERE id=$1`, id).Scan)
}

// ActiveProxySession returns the task's currently-capturing session, if any.
func (d *DB) ActiveProxySession(taskID int64) (ProxySession, bool, error) {
	if d == nil || taskID <= 0 {
		return ProxySession{}, false, errors.New("tarefa inválida para sessão de proxy")
	}
	s, err := scanProxySession(d.QueryRow(`SELECT `+proxySessionCols+`
FROM task_proxy_sessions WHERE task_id=$1 AND status='capturing' ORDER BY id DESC LIMIT 1`, taskID).Scan)
	if err == sql.ErrNoRows {
		return ProxySession{}, false, nil
	}
	if err != nil {
		return ProxySession{}, false, err
	}
	return s, true, nil
}

// ListProxySessions returns a task's capture sessions, newest first.
func (d *DB) ListProxySessions(taskID int64, limit int) ([]ProxySession, error) {
	if d == nil || taskID <= 0 {
		return nil, errors.New("tarefa inválida para sessões de proxy")
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := d.Query(`SELECT `+proxySessionCols+`
FROM task_proxy_sessions WHERE task_id=$1 ORDER BY id DESC LIMIT $2`, taskID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ProxySession
	for rows.Next() {
		s, err := scanProxySession(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}
