package server

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/BaaRai/NeuroArtex/agent"
	"github.com/BaaRai/NeuroArtex/db"
	"github.com/BaaRai/NeuroArtex/scopenet"
	actool "github.com/Autumn-27/norma/tool"
)

// taskLocateHead issues a single HTTP HEAD to an in-scope URL and returns ONLY
// the status line and a safe subset of response headers — never the body. It is
// the code-level enforcement of the exposicao_pii specialist's LOCATE-NOT-EXTRACT
// rule: the tool is structurally incapable of returning response content, so a
// dispatched specialist can prove that a file is publicly reachable (status plus
// Content-Type / Content-Length / Last-Modified) without ever downloading, reading
// or re-identifying the PII it may hold. Unlike task_account_http it uses no
// account, sends no request body, and never reads the response body. It reuses the
// same dispatch authorization, task scope, global-block and request-budget checks.
func (s *Server) taskLocateHead(ctx context.Context, in json.RawMessage) (actool.Result, error) {
	var raw struct {
		DispatchID int64  `json:"dispatch_id"`
		URL        string `json:"url"`
	}
	if err := json.Unmarshal(in, &raw); err != nil {
		return actool.Errorf("entrada inválida"), nil
	}
	if len(raw.URL) > 2048 {
		return actool.Errorf("URL excede o limite"), nil
	}
	dispatch, err := s.m.PG().TaskSpecialistDispatchByID(raw.DispatchID)
	if err != nil {
		return actool.Errorf("despacho não encontrado"), nil
	}
	run := agent.RunInfoFrom(ctx)
	if run.AgentKey != dispatch.AgentKey || !specialistDispatchSessionAllowed(run.SessionID, dispatch) {
		return actool.Errorf("ferramenta reservada ao especialista despachado"), nil
	}
	task, ok := s.m.Task(strconv.FormatInt(dispatch.TaskID, 10))
	if !ok || task.Paused || task.Queued || isTerminalStatus(task.lifecycleSnapshot().Status) {
		return actool.Errorf("tarefa indisponível"), nil
	}
	parsed, err := url.Parse(raw.URL)
	if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Hostname() == "" || parsed.User != nil || parsed.Fragment != "" || strings.Contains(raw.URL, "{{") {
		return actool.Errorf("URL inválida"), nil
	}
	rules, err := s.m.Assets().ListTaskInterceptRules(dispatch.TaskID)
	if err != nil {
		return actool.Errorf("não foi possível verificar o escopo"), nil
	}
	if !taskAccountHostAllowed(parsed, rules) {
		return actool.Errorf("host fora dos alvos autorizados da tarefa"), nil
	}
	globalRules, err := s.m.PG().ListAssetInterceptRules()
	if err != nil {
		return actool.Errorf("não foi possível verificar os bloqueios globais"), nil
	}
	host := parsed.Hostname()
	if net.ParseIP(host) != nil {
		if _, _, blocked := db.MatchAssetInterceptRules(globalRules, nil, []string{host}, []string{parsed.String()}); blocked {
			return actool.Errorf("host bloqueado pelas regras globais"), nil
		}
	} else if _, _, blocked := db.MatchAssetInterceptRules(globalRules, []string{host}, nil, []string{parsed.String()}); blocked {
		return actool.Errorf("host bloqueado pelas regras globais"), nil
	}
	var used int
	if err := s.m.PG().QueryRow(`UPDATE task_specialist_dispatches SET requests_used=requests_used+1
WHERE id=$1 AND status='running' AND requests_used<max_requests RETURNING requests_used`, dispatch.ID).Scan(&used); err != nil {
		return actool.Errorf("orçamento de requisições da execução esgotado"), nil
	}
	client, cleanup, err := scopenet.NewHTTPClient(s.m.PG(), dispatch.TaskID, 20*time.Second)
	if err != nil {
		return actool.Errorf("proxy de escopo indisponível: " + err.Error()), nil
	}
	defer cleanup()
	// A redirect is reported via the Location header, never followed: following one
	// could turn a HEAD into a body GET or leave the authorized host.
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	request, err := http.NewRequestWithContext(ctx, http.MethodHead, parsed.String(), nil)
	if err != nil {
		return actool.Errorf("requisição inválida"), nil
	}
	request.Header.Set("User-Agent", "norma/0.4")
	response, err := client.Do(request)
	if err != nil {
		return actool.Errorf("HEAD falhou pelo proxy de escopo: " + err.Error()), nil
	}
	// Defensive: a correct HEAD response carries no body, and this tool never reads
	// one even if a misbehaving server sends it — only headers leave this function,
	// so LOCATE-NOT-EXTRACT holds structurally, not just by prompt instruction.
	defer response.Body.Close()
	if response.Header.Get("X-Artex-Scope-Denied") == "1" {
		return actool.Errorf("ARTEX bloqueou a URL fora do escopo da tarefa"), nil
	}
	return headOnlyResult(response, used)
}

// headOnlyResult builds the tool result from a response WITHOUT ever reading its
// body: only the status and a safe, fixed subset of headers leave this function.
// Set-Cookie, Authorization and anything outside the allowlist are dropped, and
// the body is never touched — so LOCATE-NOT-EXTRACT holds structurally. A future
// edit that tries to return content has to defeat this function and its test.
func headOnlyResult(response *http.Response, used int) (actool.Result, error) {
	headers := map[string]string{}
	for _, key := range []string{"Content-Type", "Content-Length", "Content-Disposition", "Last-Modified", "ETag", "Accept-Ranges", "Location"} {
		if value := response.Header.Get(key); value != "" {
			headers[key] = value
		}
	}
	return jsonResult(map[string]any{
		"status":        response.StatusCode,
		"headers":       headers,
		"requests_used": used,
		"note":          "HEAD somente: o corpo nunca é lido nem retornado (LOCATE-NOT-EXTRACT).",
	})
}
