package server

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/BaaRai/NeuroArtex/db"
	"github.com/BaaRai/NeuroArtex/server/perm"
	"github.com/BaaRai/NeuroArtex/traffic"
)

// Operator-driven capture proxy ("Burp with source map") API. The operator
// points their OWN browser (Firefox or Chromium) at a per-task recording proxy,
// browses the authorized target, and every request/response is recorded into
// the traffic engine under that task — gated by the same per-task egress policy
// as the agent browser (browserTaskPinDial: in-scope hosts only, localhost and
// the LLM gateway hard-denied). On "finish" the capture is correlated and the
// access-control / IDOR specialists are nudged to run over it.
//
//	POST /api/tasks/{id}/proxy-session         start capture → {session_id, proxy_addr, proxy_url, ca_url}
//	POST /api/tasks/{id}/proxy-session/finish  stop capture, trigger correlation + planner dispatch
//	GET  /api/tasks/{id}/proxy-session          active session + recent sessions
//	GET  /api/tasks/{id}/proxy-session/ca       download the MITM CA (PEM) to trust in the browser
//	GET  /api/tasks/{id}/traffic-graph          source-map graph of the task's captured traffic
//
// All of them sit behind requireAuth like every other /api route.

// userProxySession is one live operator capture proxy for a task. The pointer
// is held so Close can tear the listener down on "finish"; the captured
// exchanges themselves live in the traffic engine, keyed by task id.
type userProxySession struct {
	bp        *traffic.BrowserProxy
	sessionID int64
	taskID    int64
}

// userProxyManager tracks the live capture proxies, one per task at a time.
type userProxyManager struct {
	mu   sync.Mutex
	live map[int64]*userProxySession
}

func newUserProxyManager() *userProxyManager {
	return &userProxyManager{live: map[int64]*userProxySession{}}
}

func (u *userProxyManager) get(taskID int64) (*userProxySession, bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	s, ok := u.live[taskID]
	return s, ok
}

func (u *userProxyManager) put(s *userProxySession) {
	u.mu.Lock()
	u.live[s.taskID] = s
	u.mu.Unlock()
}

// take removes and returns the live session for a task, if any.
func (u *userProxyManager) take(taskID int64) (*userProxySession, bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	s, ok := u.live[taskID]
	if ok {
		delete(u.live, taskID)
	}
	return s, ok
}

// closeAll tears down every live capture proxy (server shutdown).
func (u *userProxyManager) closeAll() {
	u.mu.Lock()
	live := u.live
	u.live = map[int64]*userProxySession{}
	u.mu.Unlock()
	for _, s := range live {
		if s.bp != nil {
			_ = s.bp.Close()
		}
	}
}

// proxyTaskID parses a Task's id as the int64 task row id. Synthetic ids (e.g.
// finding retests, "retest-N") are not backed by a task row and are rejected.
func proxyTaskID(t *Task) (int64, bool) {
	if t == nil {
		return 0, false
	}
	id, err := strconv.ParseInt(strings.TrimSpace(t.ID), 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}

func (s *Server) proxySessions() *userProxyManager {
	s.userProxiesOnce.Do(func() {
		s.userProxies = newUserProxyManager()
		// Tear every live capture proxy down when the server shuts down (s.ctx is
		// the server-lifetime context, canceled by http.Server.Shutdown).
		if s.ctx != nil {
			go func() {
				<-s.ctx.Done()
				s.userProxies.closeAll()
			}()
		}
	})
	return s.userProxies
}

func (s *Server) registerProxySessionRoutes(mux *apiMux) {
	s.handle(mux, "POST /api/tasks/{id}/proxy-session", perm.Authenticated, s.startProxySession)
	s.handle(mux, "POST /api/tasks/{id}/proxy-session/finish", perm.Authenticated, s.finishProxySession)
	s.handle(mux, "GET /api/tasks/{id}/proxy-session", perm.Authenticated, s.getProxySession)
	s.handle(mux, "GET /api/tasks/{id}/proxy-session/ca", perm.Authenticated, s.proxySessionCA)
	s.handle(mux, "GET /api/tasks/{id}/traffic-graph", perm.Authenticated, s.trafficSourceMap)
	s.handle(mux, "GET /api/tasks/{id}/traffic-graph/suggest", perm.Authenticated, s.trafficGraphSuggest)
	s.handle(mux, "POST /api/tasks/{id}/traffic-graph/nudge", perm.Authenticated, s.trafficGraphNudge)
}

type proxySessionDTO struct {
	SessionID  int64  `json:"session_id"`
	TaskID     int64  `json:"task_id"`
	Status     string `json:"status"`
	Label      string `json:"label,omitempty"`
	ProxyAddr  string `json:"proxy_addr,omitempty"`
	ProxyURL   string `json:"proxy_url,omitempty"`
	CAURL      string `json:"ca_url,omitempty"`
	Recording  bool   `json:"recording"`
	StartedAt  string `json:"started_at,omitempty"`
	FinishedAt string `json:"finished_at,omitempty"`
}

func (s *Server) proxyDTO(row db.ProxySession, bp *traffic.BrowserProxy) proxySessionDTO {
	dto := proxySessionDTO{
		SessionID: row.ID,
		TaskID:    row.TaskID,
		Status:    row.Status,
		Label:     row.Label,
		ProxyAddr: row.ListenAddr,
	}
	if !row.StartedAt.IsZero() {
		dto.StartedAt = row.StartedAt.Format(time.RFC3339)
	}
	if row.FinishedAt.Valid {
		dto.FinishedAt = row.FinishedAt.Time.Format(time.RFC3339)
	}
	if bp != nil {
		dto.ProxyAddr = bp.Addr()
		dto.ProxyURL = bp.URL()
		dto.Recording = bp.Recording()
	}
	// The CA is worth installing only while a live listener is accepting traffic.
	if row.Status == "capturing" {
		dto.CAURL = fmt.Sprintf("/api/tasks/%d/proxy-session/ca", row.TaskID)
	}
	return dto
}

// startProxySession binds a long-lived per-task recording proxy for the
// operator's own browser and opens a capture session. Requires traffic capture
// to be on (the proxy records into the engine; without it there is nothing to
// correlate on finish). One live session per task: a second start returns the
// one already running.
func (s *Server) startProxySession(w http.ResponseWriter, r *http.Request) {
	t, ok := s.m.Task(r.PathValue("id"))
	if !ok {
		writeErr(w, 404, "task not found")
		return
	}
	if s.m.pg == nil {
		writeErr(w, 503, "o armazenamento de tarefas está indisponível")
		return
	}
	if s.m.traffic == nil || !s.m.TrafficEnabled() {
		writeErr(w, 409, "a captura de tráfego está desligada; ligue-a para gravar a sessão de proxy")
		return
	}
	taskID, ok := proxyTaskID(t)
	if !ok {
		writeErr(w, 400, "sessão de captura exige uma task com id numérico")
		return
	}
	if live, ok := s.proxySessions().get(taskID); ok {
		if row, err := s.m.pg.ProxySession(live.sessionID); err == nil {
			writeJSON(w, 200, s.proxyDTO(row, live.bp))
			return
		}
	}
	var body struct {
		Label string `json:"label"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&body)
	}
	taskIDStr := t.ID
	cfg := traffic.BrowserProxyConfig{
		Traffic:            s.m.traffic,
		TaskID:             taskIDStr,
		Dial:               s.m.browserTaskPinDial(taskIDStr),
		NoiseFilterContext: s.m.browserTaskNoiseFilter(taskIDStr),
		// The operator's browser points at this task-dedicated loopback listener
		// on its bare URL; a direct browser proxy config cannot carry userinfo.
		AllowUnauthenticated: true,
	}
	bp, err := traffic.StartBrowserProxy(cfg)
	if err != nil {
		writeErr(w, 500, "iniciar proxy de captura: "+err.Error())
		return
	}
	sessionID, err := s.m.pg.CreateProxySession(taskID, strings.TrimSpace(body.Label), bp.Addr())
	if err != nil {
		_ = bp.Close()
		writeErr(w, 500, "criar sessão de proxy: "+err.Error())
		return
	}
	s.proxySessions().put(&userProxySession{bp: bp, sessionID: sessionID, taskID: taskID})
	row, err := s.m.pg.ProxySession(sessionID)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, s.proxyDTO(row, bp))
}

// finishProxySession tears down the live listener, marks the session finished,
// and triggers the correlation + specialist dispatch (Fase 2).
func (s *Server) finishProxySession(w http.ResponseWriter, r *http.Request) {
	t, ok := s.m.Task(r.PathValue("id"))
	if !ok {
		writeErr(w, 404, "task not found")
		return
	}
	if s.m.pg == nil {
		writeErr(w, 503, "o armazenamento de tarefas está indisponível")
		return
	}
	taskID, ok := proxyTaskID(t)
	if !ok {
		writeErr(w, 400, "sessão de captura exige uma task com id numérico")
		return
	}
	var sessionID int64
	if live, had := s.proxySessions().take(taskID); had {
		_ = live.bp.Close()
		sessionID = live.sessionID
	} else {
		row, found, err := s.m.pg.ActiveProxySession(taskID)
		if err != nil || !found {
			writeErr(w, 409, "nenhuma sessão de captura ativa para esta task")
			return
		}
		sessionID = row.ID
	}
	if err := s.m.pg.FinishProxySession(sessionID); err != nil {
		writeErr(w, 500, "finalizar sessão de proxy: "+err.Error())
		return
	}
	s.triggerProxySessionAnalysis(t, sessionID)
	row, err := s.m.pg.ProxySession(sessionID)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, s.proxyDTO(row, nil))
}

// triggerProxySessionAnalysis is the "finish → planner" bridge. The recorded
// traffic already feeds the planner's passive signals (surface, object-flow,
// access gaps); this moves the session into "analyzing" and wakes the planner
// with an operator hint to correlate the capture and dispatch the access-control
// / IDOR specialists (owasp_a01, js_apis) over the observed endpoints and tokens.
func (s *Server) triggerProxySessionAnalysis(t *Task, sessionID int64) {
	if t == nil || s.m == nil || s.m.pg == nil {
		return
	}
	_ = s.m.pg.SetProxySessionStatus(sessionID, "analyzing")
	hint := "Sessão de captura do operador finalizada. O tráfego gravado desta task está no motor de tráfego: " +
		"correlacione a superfície de endpoints e os fluxos de objeto (producer→consumer entre identidades) e " +
		"despache as checagens de controle de acesso/IDOR (owasp_a01, js_apis) sobre os endpoints e tokens observados."
	t.NotifyHint("operator", []string{hint})
}

// getProxySession returns the task's active capture session (if any) and its
// recent sessions.
func (s *Server) getProxySession(w http.ResponseWriter, r *http.Request) {
	t, ok := s.m.Task(r.PathValue("id"))
	if !ok {
		writeErr(w, 404, "task not found")
		return
	}
	if s.m.pg == nil {
		writeErr(w, 503, "o armazenamento de tarefas está indisponível")
		return
	}
	taskID, ok := proxyTaskID(t)
	if !ok {
		writeErr(w, 400, "sessão de captura exige uma task com id numérico")
		return
	}
	sessions, err := s.m.pg.ListProxySessions(taskID, 20)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	var active *proxySessionDTO
	if live, ok := s.proxySessions().get(taskID); ok {
		if row, err := s.m.pg.ProxySession(live.sessionID); err == nil {
			d := s.proxyDTO(row, live.bp)
			active = &d
		}
	}
	out := make([]proxySessionDTO, 0, len(sessions))
	for _, row := range sessions {
		out = append(out, s.proxyDTO(row, nil))
	}
	writeJSON(w, 200, map[string]any{
		"enabled":  s.m.traffic != nil && s.m.TrafficEnabled(),
		"active":   active,
		"sessions": out,
	})
}

// proxySessionCA serves the recording proxy's CA certificate (PEM) so the
// operator can import it into their browser to trust the MITM-resigned HTTPS
// certificates. The CA is process-wide; the task scope here is only for auth.
func (s *Server) proxySessionCA(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.m.Task(r.PathValue("id")); !ok {
		writeErr(w, 404, "task not found")
		return
	}
	caPath := strings.TrimSpace(s.m.ProxyCACert())
	if caPath == "" {
		writeErr(w, 409, "a captura de tráfego está desligada; não há CA para baixar")
		return
	}
	pem, err := os.ReadFile(caPath)
	if err != nil {
		writeErr(w, 500, "ler CA: "+err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/x-x509-ca-cert")
	w.Header().Set("Content-Disposition", `attachment; filename="artex-proxy-ca.pem"`)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(200)
	_, _ = w.Write(pem)
}

// trafficSourceMap serves the "source map" of a task's captured traffic: routes
// as nodes connected by redirect / Referer / HTML-link navigation edges, each
// route hanging off a host anchor. Read-only over whatever has been captured so
// far — no active capture session is required.
func (s *Server) trafficSourceMap(w http.ResponseWriter, r *http.Request) {
	t, ok := s.m.Task(r.PathValue("id"))
	if !ok {
		writeErr(w, 404, "task not found")
		return
	}
	if s.m.traffic == nil {
		writeErr(w, 503, "a captura de tráfego está desligada")
		return
	}
	g, err := s.m.traffic.SourceMapForTask(r.Context(), t.ID)
	if err != nil {
		writeErr(w, 500, "montar source map: "+err.Error())
		return
	}
	writeJSON(w, 200, g)
}
