package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/BaaRai/NeuroArtex/agent"
	"github.com/BaaRai/NeuroArtex/db"
	"github.com/BaaRai/NeuroArtex/scopenet"
	actool "github.com/Autumn-27/norma/tool"
)

// taskAccountHTTP lets a dispatched specialist exercise a task-owned account
// without putting its password into a prompt, tool input, activity, or graph.
// Each account has its own cookie jar; process restarts require a fresh login.
func (s *Server) taskAccountHTTP(ctx context.Context, in json.RawMessage) (actool.Result, error) {
	var raw struct {
		DispatchID int64             `json:"dispatch_id"`
		Slot       string            `json:"slot"`
		Operation  string            `json:"operation"`
		Method     string            `json:"method"`
		URL        string            `json:"url"`
		Headers    map[string]string `json:"headers"`
		Body       string            `json:"body"`
	}
	if err := json.Unmarshal(in, &raw); err != nil {
		return actool.Errorf("entrada inválida"), nil
	}
	if raw.Slot != "A" && raw.Slot != "B" {
		return actool.Errorf("selecione a conta A ou B"), nil
	}
	if raw.Operation != "login" && raw.Operation != "register" && raw.Operation != "request" {
		return actool.Errorf("operação inválida"), nil
	}
	method := strings.ToUpper(strings.TrimSpace(raw.Method))
	if method != "GET" && method != "POST" && method != "PUT" && method != "PATCH" && method != "DELETE" {
		return actool.Errorf("método HTTP inválido"), nil
	}
	if len(raw.Body) > 32768 || len(raw.URL) > 2048 || len(raw.Headers) > 16 {
		return actool.Errorf("requisição excede os limites"), nil
	}
	dispatch, err := s.m.PG().TaskSpecialistDispatchByID(raw.DispatchID)
	if err != nil {
		return actool.Errorf("despacho não encontrado"), nil
	}
	run := agent.RunInfoFrom(ctx)
	if run.AgentKey != dispatch.AgentKey || !specialistDispatchSessionAllowed(run.SessionID, dispatch) {
		return actool.Errorf("conta reservada ao especialista despachado"), nil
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
	account, err := s.m.PG().TaskTestAccount(dispatch.TaskID, raw.Slot)
	if err != nil {
		return actool.Errorf("conta de teste não cadastrada nesta tarefa"), nil
	}
	if raw.Operation == "register" && account.Mode != "create" {
		return actool.Errorf("cadastro permitido apenas para conta marcada como criar"), nil
	}
	password, err := s.decryptTaskTestAccount(account)
	if err != nil {
		return actool.Errorf("não foi possível abrir a conta de teste"), nil
	}
	body := strings.NewReplacer("{{username}}", account.Username, "{{password}}", password).Replace(raw.Body)
	request, err := http.NewRequestWithContext(ctx, method, parsed.String(), strings.NewReader(body))
	if err != nil {
		return actool.Errorf("requisição inválida"), nil
	}
	for name, value := range raw.Headers {
		if len(name) > 80 || len(value) > 1024 || strings.Contains(value, "{{password}}") || strings.EqualFold(name, "Host") || strings.EqualFold(name, "Cookie") || strings.EqualFold(name, "Authorization") || strings.EqualFold(name, "Proxy-Authorization") {
			return actool.Errorf("cabeçalho não permitido"), nil
		}
		request.Header.Set(name, value)
	}
	var used int
	if err := s.m.PG().QueryRow(`UPDATE task_specialist_dispatches SET requests_used=requests_used+1
WHERE id=$1 AND status='running' AND requests_used<max_requests RETURNING requests_used`, dispatch.ID).Scan(&used); err != nil {
		return actool.Errorf("orçamento de requisições da execução esgotado"), nil
	}
	if raw.Operation == "register" {
		_ = s.m.PG().SetTaskTestAccountRegistrationStatus(dispatch.TaskID, raw.Slot, "attempted")
	}
	client, err := s.testAccountClient(dispatch.TaskID, dispatch.ID, raw.Slot)
	if err != nil {
		return actool.Errorf("sessão de teste indisponível"), nil
	}
	scopedClient, cleanup, err := scopenet.NewHTTPClient(s.m.PG(), dispatch.TaskID, 25*time.Second)
	if err != nil {
		return actool.Errorf("proxy de escopo indisponível: " + err.Error()), nil
	}
	defer cleanup()
	scopedClient.Jar = client.Jar
	scopedClient.CheckRedirect = client.CheckRedirect
	response, err := scopedClient.Do(request)
	if err != nil {
		return actool.Errorf("requisição da conta falhou: " + err.Error()), nil
	}
	defer response.Body.Close()
	responseBody, err := io.ReadAll(io.LimitReader(response.Body, 16385))
	if err != nil {
		return actool.Errorf("resposta indisponível"), nil
	}
	truncated := len(responseBody) > 16384
	if truncated {
		responseBody = responseBody[:16384]
	}
	outputHeaders := map[string]string{}
	for _, key := range []string{"Content-Type", "Location", "Cache-Control", "ETag"} {
		if value := response.Header.Get(key); value != "" {
			outputHeaders[key] = strings.ReplaceAll(value, password, "[segredo]")
		}
	}
	responseText := strings.ReplaceAll(string(responseBody), password, "[segredo]")
	var traceID int64
	if err := s.m.PG().QueryRow(`INSERT INTO task_account_http_traces(task_id,dispatch_id,account_slot,operation,method,url,request_body_template,response_status,response_body)
VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING id`, dispatch.TaskID, dispatch.ID, raw.Slot, raw.Operation,
		method, parsed.String(), strings.ReplaceAll(raw.Body, password, "[segredo]"), response.StatusCode, responseText).Scan(&traceID); err != nil {
		return actool.Errorf("resposta recebida, mas a prova não pôde ser armazenada"), nil
	}
	return jsonResult(map[string]any{"status": response.StatusCode, "headers": outputHeaders, "requests_used": used,
		"body": responseText, "truncated": truncated, "trace_id": traceID,
		"account_slot": raw.Slot, "operation": raw.Operation})
}

func (s *Server) getTaskAccountTraces(ctx context.Context, raw json.RawMessage) (actool.Result, error) {
	var input struct {
		DispatchID       int64 `json:"dispatch_id"`
		SourceDispatchID int64 `json:"source_dispatch_id"`
	}
	if json.Unmarshal(raw, &input) != nil || input.DispatchID <= 0 {
		return actool.Errorf("despacho inválido"), nil
	}
	current, err := s.m.PG().TaskSpecialistDispatchByID(input.DispatchID)
	if err != nil {
		return actool.Errorf("despacho inexistente"), nil
	}
	run := agent.RunInfoFrom(ctx)
	if run.AgentKey != current.AgentKey || !specialistDispatchSessionAllowed(run.SessionID, current) {
		return actool.Errorf("acesso negado"), nil
	}
	sourceID := input.SourceDispatchID
	if sourceID == 0 {
		sourceID = current.ID
	}
	if sourceID != current.ID {
		if current.AgentKey != "validador_independente" {
			return actool.Errorf("somente o validador consulta outra execução"), nil
		}
		source, err := s.m.PG().TaskSpecialistDispatchByID(sourceID)
		if err != nil || source.TaskID != current.TaskID || source.IntentID != current.IntentID {
			return actool.Errorf("origem de outra intenção"), nil
		}
	}
	rows, err := s.m.PG().Query(`SELECT id,account_slot,operation,method,url,request_body_template,response_status,response_body,created_at
FROM task_account_http_traces WHERE task_id=$1 AND dispatch_id=$2 ORDER BY id LIMIT 50`, current.TaskID, sourceID)
	if err != nil {
		return actool.Errorf("não foi possível ler a prova"), nil
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id int64
		var slot, operation, method, urlStr, body, responseBody string
		var status int
		var created time.Time
		if err := rows.Scan(&id, &slot, &operation, &method, &urlStr, &body, &status, &responseBody, &created); err != nil {
			return actool.Errorf("falha na prova"), nil
		}
		items = append(items, map[string]any{"trace_id": id, "account_slot": slot, "operation": operation, "method": method, "url": urlStr, "request_body_template": body, "response_status": status, "response_body": responseBody, "created_at": created})
	}
	if rows.Err() != nil {
		return actool.Errorf("falha na prova"), nil
	}
	return jsonResult(map[string]any{"dispatch_id": sourceID, "traces": items})
}

func taskAccountHostAllowed(target *url.URL, rules []db.AssetInterceptRule) bool {
	host := strings.ToLower(strings.TrimSuffix(target.Hostname(), "."))
	domains, ips := []string{}, []string{}
	if net.ParseIP(host) != nil {
		ips = append(ips, host)
	} else {
		domains = append(domains, host)
	}
	blocks, allows := []db.AssetInterceptRule{}, []db.AssetInterceptRule{}
	hasAllow := false
	for _, rule := range rules {
		if rule.Action == "block" {
			blocks = append(blocks, rule)
		}
		if rule.Action == "allow" {
			allows = append(allows, rule)
			if rule.Enabled {
				hasAllow = true
			}
		}
	}
	return hasAllow && db.EvaluateAssetGate(blocks, allows, domains, ips, []string{target.String()}).Allowed
}

func (s *Server) testAccountClient(taskID, dispatchID int64, slot string) (*http.Client, error) {
	s.testAccountMu.Lock()
	defer s.testAccountMu.Unlock()
	if s.testAccountClients == nil {
		s.testAccountClients = make(map[string]*http.Client)
	}
	key := fmt.Sprintf("%d:%d:%s", taskID, dispatchID, slot)
	if client := s.testAccountClients[key]; client != nil {
		return client, nil
	}
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, err
	}
	client := &http.Client{Timeout: 25 * time.Second, Jar: jar,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}
	// The caller replaces this client's transport with the scoped HTTP proxy.
	// Keep only the cookie jar and redirect policy here; credentials are recorded
	// solely in the tool's sanitized trace, never by the recording MITM.
	if len(s.testAccountClients) >= 200 {
		for oldestKey := range s.testAccountClients {
			delete(s.testAccountClients, oldestKey)
			break
		}
	}
	s.testAccountClients[key] = client
	return client, nil
}
