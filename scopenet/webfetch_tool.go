package scopenet

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"time"

	actool "github.com/Autumn-27/norma/tool"
	"github.com/BaaRai/NeuroArtex/db"
)

// NewTaskWebFetch keeps the SDK WebFetch schema and HTML rendering, but performs
// every remote request through the task-scoped proxy. The SDK's own proxied
// WebFetch retries directly after some proxy errors, so it must not be enabled
// for task sessions.
func NewTaskWebFetch(database *db.DB, taskID int64, neverProvider ...func(context.Context) ([]netip.Prefix, error)) actool.CoreTool {
	t := &taskWebFetch{CoreTool: actool.NewWebFetch(actool.WebFetchConfig{}), db: database, taskID: taskID}
	if len(neverProvider) > 0 {
		t.neverProvider = neverProvider[0]
	}
	return t
}

type taskWebFetch struct {
	actool.CoreTool
	db            *db.DB
	taskID        int64
	neverProvider func(context.Context) ([]netip.Prefix, error)
}

func (t *taskWebFetch) Description() string {
	base := t.CoreTool.Description()
	if t.db == nil || t.taskID <= 0 {
		return base + " Política HTTP da tarefa indisponível; a chamada será bloqueada."
	}
	headers, err := t.db.TaskRequiredHeaders(t.taskID)
	if err != nil {
		return base + " Política de cabeçalhos indisponível; a chamada será bloqueada."
	}
	if len(headers) == 0 {
		return base
	}
	names := make([]string, 0, len(headers))
	for _, header := range headers {
		names = append(names, header.Name)
	}
	return base + " O ARTEX aplica automaticamente os cabeçalhos obrigatórios " + strings.Join(names, ", ") + " em cada requisição WebFetch, inclusive após redirecionamentos HTTPS. Não os adicione manualmente. Uma resposta HTTP 403 do alvo, isoladamente, não prova falta do cabeçalho."
}

func (t *taskWebFetch) Call(ctx context.Context, input json.RawMessage, tc *actool.ToolContext) (actool.Result, error) {
	var in struct {
		URL     string `json:"url"`
		Extract bool   `json:"extract"`
	}
	if err := json.Unmarshal(input, &in); err != nil {
		return actool.Errorf("argumentos inválidos para WebFetch"), nil
	}
	if !strings.HasPrefix(in.URL, "http://") && !strings.HasPrefix(in.URL, "https://") {
		return actool.Errorf("URL deve começar com http:// ou https://"), nil
	}
	u, err := url.Parse(in.URL)
	if err != nil || u.Hostname() == "" || u.User != nil {
		return actool.Errorf("URL inválida"), nil
	}
	if isStaticFetchAsset(u.Path) {
		return actool.Errorf("WebFetch não busca arquivos estáticos; use uma ferramenta de reconhecimento de ativos"), nil
	}
	if t.db == nil || t.taskID <= 0 {
		return actool.Errorf("política de escopo indisponível"), nil
	}
	headers, err := t.db.TaskRequiredHeaders(t.taskID)
	if err != nil {
		return actool.Errorf("política de cabeçalhos indisponível: " + err.Error()), nil
	}
	var never []netip.Prefix
	if t.neverProvider != nil {
		never, err = t.neverProvider(ctx)
		if err != nil {
			return actool.Errorf("política de rede indisponível: " + err.Error()), nil
		}
	}
	// This trusted transport checks the full URL on every request and redirect,
	// then dials the authorized pinned IP. Worker/MCP CONNECT remains opaque and
	// denied for tasks with URL exclusions.
	client := &http.Client{Timeout: 30 * time.Second, Transport: &requiredHeaderTransport{
		scope: &scopedHandler{db: t.db, taskID: t.taskID, inspectURL: true, never: never}, headers: headers,
	}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, in.URL, nil)
	if err != nil {
		return actool.Errorf("URL inválida"), nil
	}
	req.Header.Set("User-Agent", "norma/0.4")
	resp, err := client.Do(req)
	if err != nil {
		if strings.Contains(err.Error(), "fora do escopo") || strings.Contains(err.Error(), "caminho excluído") {
			return actool.Errorf("ARTEX bloqueou a URL fora do escopo da tarefa"), nil
		}
		return actool.Errorf("falha ao buscar URL pelo proxy de escopo: " + err.Error()), nil
	}
	defer resp.Body.Close()
	if resp.Header.Get("X-Artex-Scope-Denied") == "1" {
		return actool.Errorf("ARTEX bloqueou a URL fora do escopo da tarefa"), nil
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return actool.Errorf("falha ao ler resposta do alvo"), nil
	}
	// Render the already-fetched response locally through the SDK WebFetch. Its
	// renderer sees only this loopback server, never the target. Location is not
	// copied, so even a final 3xx cannot trigger an unscoped redirect.
	replay := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		for _, name := range []string{"Content-Type", "Server", "X-Powered-By"} {
			if value := resp.Header.Get(name); value != "" {
				w.Header().Set(name, value)
			}
		}
		w.WriteHeader(resp.StatusCode)
		_, _ = io.Copy(w, bytes.NewReader(body))
	}))
	defer replay.Close()
	replayInput, _ := json.Marshal(map[string]any{"url": replay.URL + "/page", "extract": in.Extract})
	result, err := t.CoreTool.Call(ctx, replayInput, tc)
	if err != nil {
		return actool.Errorf("falha ao formatar resposta do WebFetch"), nil
	}
	for index := range result.Content {
		result.Content[index].Text = strings.Replace(result.Content[index].Text, replay.URL+"/page", in.URL, 1)
	}
	return result, nil
}

func isStaticFetchAsset(path string) bool {
	path = strings.ToLower(path)
	for _, suffix := range []string{".js", ".mjs", ".cjs", ".css", ".map", ".png", ".jpg", ".jpeg", ".gif", ".svg", ".webp", ".avif", ".ico", ".bmp", ".woff", ".woff2", ".ttf", ".otf", ".eot", ".wasm", ".mp4", ".webm", ".mp3", ".wav", ".ogg"} {
		if strings.HasSuffix(path, suffix) {
			return true
		}
	}
	return false
}
