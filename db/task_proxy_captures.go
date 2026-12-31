package db

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"time"
)

// MaxProxyCaptureBody caps each stored request/response body. Larger bodies are
// truncated with the matching *_truncated flag set.
const MaxProxyCaptureBody = 65536

// ProxySession groups one browsing run of the Burp-style capture proxy. The
// proxy listens on listen_addr, Chrome is pointed at it, and every request it
// relays becomes a ProxyCapture under the session.
type ProxySession struct {
	ID         int64        `json:"id"`
	TaskID     int64        `json:"task_id"`
	Label      string       `json:"label"`
	Status     string       `json:"status"`
	ListenAddr string       `json:"listen_addr"`
	StartedAt  time.Time    `json:"started_at"`
	FinishedAt sql.NullTime `json:"finished_at"`
	Captures   int          `json:"captures"`
}

// ProxyCapture is one request/response relayed by the capture proxy. Bodies are
// size-capped; headers keep their raw multi-value form. Tokens and cookies are
// retained on purpose — they are the raw material the analysis pipeline reads —
// and never leave this local database.
type ProxyCapture struct {
	ID            int64       `json:"id"`
	SessionID     int64       `json:"session_id"`
	TaskID        int64       `json:"task_id"`
	Scheme        string      `json:"scheme"`
	Method        string      `json:"method"`
	Host          string      `json:"host"`
	Path          string      `json:"path"`
	URL           string      `json:"url"`
	Status        int         `json:"status"`
	ContentType   string      `json:"content_type"`
	Referer       string      `json:"referer"`
	ReqHeaders    http.Header `json:"req_headers"`
	ReqBody       string      `json:"req_body"`
	RespHeaders   http.Header `json:"resp_headers"`
	RespBody      string      `json:"resp_body"`
	InScope       bool        `json:"in_scope"`
	ReqTruncated  bool        `json:"req_truncated"`
	RespTruncated bool        `json:"resp_truncated"`
	CreatedAt     time.Time   `json:"created_at"`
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

// FinishProxySession marks a session finished and stamps finished_at.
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
	err := scan(&s.ID, &s.TaskID, &s.Label, &s.Status, &s.ListenAddr, &s.StartedAt, &s.FinishedAt, &s.Captures)
	return s, err
}

// ProxySession reads one session with its capture count.
func (d *DB) ProxySession(id int64) (ProxySession, error) {
	if d == nil || id <= 0 {
		return ProxySession{}, errors.New("sessão de proxy inválida")
	}
	return scanProxySession(d.QueryRow(`SELECT s.id,s.task_id,s.label,s.status,s.listen_addr,s.started_at,s.finished_at,
(SELECT count(*) FROM task_proxy_captures c WHERE c.session_id=s.id)
FROM task_proxy_sessions s WHERE s.id=$1`, id).Scan)
}

// ListProxySessions returns a task's capture sessions, newest first.
func (d *DB) ListProxySessions(taskID int64, limit int) ([]ProxySession, error) {
	if d == nil || taskID <= 0 {
		return nil, errors.New("tarefa inválida para sessões de proxy")
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := d.Query(`SELECT s.id,s.task_id,s.label,s.status,s.listen_addr,s.started_at,s.finished_at,
(SELECT count(*) FROM task_proxy_captures c WHERE c.session_id=s.id)
FROM task_proxy_sessions s WHERE s.task_id=$1 ORDER BY s.id DESC LIMIT $2`, taskID, limit)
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

// InsertProxyCapture persists one relayed request/response and returns its id.
// Bodies over MaxProxyCaptureBody are truncated here as a defensive backstop.
func (d *DB) InsertProxyCapture(c ProxyCapture) (int64, error) {
	if d == nil || c.SessionID <= 0 || c.TaskID <= 0 {
		return 0, errors.New("captura de proxy inválida")
	}
	if len(c.ReqBody) > MaxProxyCaptureBody {
		c.ReqBody = c.ReqBody[:MaxProxyCaptureBody]
		c.ReqTruncated = true
	}
	if len(c.RespBody) > MaxProxyCaptureBody {
		c.RespBody = c.RespBody[:MaxProxyCaptureBody]
		c.RespTruncated = true
	}
	reqHeaders, err := json.Marshal(headerOrEmpty(c.ReqHeaders))
	if err != nil {
		return 0, err
	}
	respHeaders, err := json.Marshal(headerOrEmpty(c.RespHeaders))
	if err != nil {
		return 0, err
	}
	var id int64
	err = d.QueryRow(`INSERT INTO task_proxy_captures
(session_id,task_id,scheme,method,host,path,url,status,content_type,referer,req_headers,req_body,resp_headers,resp_body,in_scope,req_truncated,resp_truncated)
VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17) RETURNING id`,
		c.SessionID, c.TaskID, c.Scheme, c.Method, c.Host, c.Path, c.URL, c.Status, c.ContentType, c.Referer,
		reqHeaders, c.ReqBody, respHeaders, c.RespBody, c.InScope, c.ReqTruncated, c.RespTruncated).Scan(&id)
	return id, err
}

// ListProxyCaptures returns a session's captures in capture order (by id).
func (d *DB) ListProxyCaptures(sessionID int64, limit int) ([]ProxyCapture, error) {
	if d == nil || sessionID <= 0 {
		return nil, errors.New("sessão de proxy inválida")
	}
	if limit <= 0 || limit > 5000 {
		limit = 1000
	}
	rows, err := d.Query(`SELECT id,session_id,task_id,scheme,method,host,path,url,status,content_type,referer,
req_headers,req_body,resp_headers,resp_body,in_scope,req_truncated,resp_truncated,created_at
FROM task_proxy_captures WHERE session_id=$1 ORDER BY id LIMIT $2`, sessionID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ProxyCapture
	for rows.Next() {
		var c ProxyCapture
		var reqHeaders, respHeaders []byte
		if err := rows.Scan(&c.ID, &c.SessionID, &c.TaskID, &c.Scheme, &c.Method, &c.Host, &c.Path, &c.URL,
			&c.Status, &c.ContentType, &c.Referer, &reqHeaders, &c.ReqBody, &respHeaders, &c.RespBody,
			&c.InScope, &c.ReqTruncated, &c.RespTruncated, &c.CreatedAt); err != nil {
			return nil, err
		}
		c.ReqHeaders = unmarshalHeader(reqHeaders)
		c.RespHeaders = unmarshalHeader(respHeaders)
		out = append(out, c)
	}
	return out, rows.Err()
}

func headerOrEmpty(h http.Header) http.Header {
	if h == nil {
		return http.Header{}
	}
	return h
}

func unmarshalHeader(raw []byte) http.Header {
	h := http.Header{}
	if len(raw) == 0 {
		return h
	}
	_ = json.Unmarshal(raw, &h)
	return h
}
