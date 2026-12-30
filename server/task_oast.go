package server

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/BaaRai/NeuroArtex/agent"
	actool "github.com/Autumn-27/norma/tool"
)

func (s *Server) createOASTProbe(ctx context.Context, raw json.RawMessage) (actool.Result, error) {
	var input struct {
		DispatchID int64  `json:"dispatch_id"`
		AssetID    int64  `json:"asset_id"`
		Label      string `json:"label"`
	}
	if json.Unmarshal(raw, &input) != nil || input.DispatchID <= 0 || input.AssetID <= 0 || len(input.Label) > 200 {
		return actool.Errorf("dados OAST inválidos"), nil
	}
	base := strings.TrimRight(strings.TrimSpace(oastPublicBaseURL()), "/")
	parsed, err := url.Parse(base)
	if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Hostname() == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" || (parsed.Path != "" && parsed.Path != "/") {
		return actool.Errorf("configure ARTEX_OAST_BASE_URL ou inicie o túnel OAST para gerar callbacks"), nil
	}
	dispatch, err := s.m.PG().TaskSpecialistDispatchByID(input.DispatchID)
	if err != nil {
		return actool.Errorf("despacho inexistente"), nil
	}
	run := agent.RunInfoFrom(ctx)
	if run.AgentKey != dispatch.AgentKey || !specialistDispatchSessionAllowed(run.SessionID, dispatch) {
		return actool.Errorf("teste OAST restrito ao despacho"), nil
	}
	if task, ok := s.m.Task(strconv.FormatInt(dispatch.TaskID, 10)); !ok || task.Paused || task.Queued || isTerminalStatus(task.lifecycleSnapshot().Status) {
		return actool.Errorf("tarefa indisponível"), nil
	}
	owned := false
	for _, id := range dispatch.AssetIDs {
		if id == input.AssetID {
			owned = true
			break
		}
	}
	if !owned {
		return actool.Errorf("ativo fora do despacho"), nil
	}
	token := make([]byte, 24)
	if _, err := rand.Read(token); err != nil {
		return actool.Errorf("falha ao criar token"), nil
	}
	encoded := base64.RawURLEncoding.EncodeToString(token)
	hash := sha256.Sum256([]byte(encoded))
	var id int64
	err = s.m.PG().QueryRow(`INSERT INTO task_oast_probes(task_id,dispatch_id,asset_id,token_hash,label)
VALUES($1,$2,$3,$4,$5) RETURNING id`, dispatch.TaskID, dispatch.ID, input.AssetID, hash[:], input.Label).Scan(&id)
	if err != nil {
		return actool.Errorf("falha ao registrar teste OAST"), nil
	}
	return jsonResult(map[string]any{"probe_id": id, "callback_url": base + "/oast/" + encoded, "expires_in_days": 7})
}

// A fresh URL file allows ngrok to rotate its public address without restarting ARTEX.
// An explicit file takes precedence; otherwise a fixed URL retains its old behavior.
func oastPublicBaseURL() string {
	if path := strings.TrimSpace(os.Getenv("ARTEX_OAST_BASE_URL_FILE")); path != "" {
		return readOASTURLFile(path)
	}
	if fixed := strings.TrimSpace(os.Getenv("ARTEX_OAST_BASE_URL")); fixed != "" {
		return fixed
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	return readOASTURLFile(filepath.Join(home, ".local", "state", "artex", "oast-ngrok-url"))
}

func readOASTURLFile(path string) string {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 2048 || time.Since(info.ModTime()) > 45*time.Second {
		return ""
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(content))
}

func (s *Server) listOASTInteractions(ctx context.Context, raw json.RawMessage) (actool.Result, error) {
	var input struct {
		DispatchID int64 `json:"dispatch_id"`
		ProbeID    int64 `json:"probe_id"`
	}
	if json.Unmarshal(raw, &input) != nil || input.DispatchID <= 0 || input.ProbeID <= 0 {
		return actool.Errorf("dados OAST inválidos"), nil
	}
	dispatch, err := s.m.PG().TaskSpecialistDispatchByID(input.DispatchID)
	if err != nil {
		return actool.Errorf("despacho inexistente"), nil
	}
	run := agent.RunInfoFrom(ctx)
	if run.AgentKey != dispatch.AgentKey || !specialistDispatchSessionAllowed(run.SessionID, dispatch) {
		return actool.Errorf("teste OAST restrito ao despacho"), nil
	}
	var owned bool
	if err := s.m.PG().QueryRow(`SELECT EXISTS(SELECT 1 FROM task_oast_probes WHERE id=$1 AND dispatch_id=$2 AND task_id=$3)`, input.ProbeID, input.DispatchID, dispatch.TaskID).Scan(&owned); err != nil || !owned {
		return actool.Errorf("teste OAST não encontrado"), nil
	}
	rows, err := s.m.PG().Query(`SELECT id,method,path,remote_addr,user_agent,created_at FROM task_oast_interactions WHERE probe_id=$1 ORDER BY id LIMIT 30`, input.ProbeID)
	if err != nil {
		return actool.Errorf("falha ao ler interações"), nil
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id int64
		var method, path, remote, userAgent string
		var created time.Time
		if err := rows.Scan(&id, &method, &path, &remote, &userAgent, &created); err != nil {
			return actool.Errorf("falha ao ler interações"), nil
		}
		items = append(items, map[string]any{"id": id, "method": method, "path": path, "remote_addr": remote, "user_agent": userAgent, "created_at": created})
	}
	if rows.Err() != nil {
		return actool.Errorf("falha ao ler interações"), nil
	}
	return jsonResult(map[string]any{"probe_id": input.ProbeID, "interactions": items})
}

// A callback is a narrow public capability, never an ARTEX authentication token.
func (s *Server) oastHTTPCallback(w http.ResponseWriter, r *http.Request) {
	if r.Method != "GET" && r.Method != "POST" && r.Method != "HEAD" {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if r.Body != nil {
		if bodySize, _ := io.Copy(io.Discard, io.LimitReader(r.Body, 4097)); bodySize > 4096 {
			w.WriteHeader(http.StatusRequestEntityTooLarge)
			return
		}
	}
	token := r.PathValue("token")
	if len(token) != 32 {
		http.NotFound(w, r)
		return
	}
	if _, err := base64.RawURLEncoding.DecodeString(token); err != nil {
		http.NotFound(w, r)
		return
	}
	hash := sha256.Sum256([]byte(token))
	var probeID int64
	if err := s.m.PG().QueryRow(`SELECT id FROM task_oast_probes WHERE token_hash=$1 AND expires_at>now()`, hash[:]).Scan(&probeID); err != nil {
		http.NotFound(w, r)
		return
	}
	remote := r.RemoteAddr
	if len(remote) > 200 {
		remote = remote[:200]
	}
	userAgent := r.UserAgent()
	if len(userAgent) > 400 {
		userAgent = userAgent[:400]
	}
	path := r.URL.EscapedPath()
	if len(path) > 500 {
		path = path[:500]
	}
	_, err := s.m.PG().Exec(`INSERT INTO task_oast_interactions(probe_id,method,path,remote_addr,user_agent)
SELECT $1,$2,$3,$4,$5 WHERE (SELECT count(*) FROM task_oast_interactions WHERE probe_id=$1)<30`, probeID, r.Method, path, remote, userAgent)
	if err != nil {
		http.Error(w, "erro", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}
