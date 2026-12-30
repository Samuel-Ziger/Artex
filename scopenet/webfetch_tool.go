package scopenet

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"time"

	"github.com/BaaRai/NeuroArtex/db"
	actool "github.com/Autumn-27/norma/tool"
)

// NewTaskWebFetch keeps the SDK WebFetch schema and HTML rendering, but performs
// every remote request through the task-scoped proxy. The SDK's own proxied
// WebFetch retries directly after some proxy errors, so it must not be enabled
// for task sessions.
func NewTaskWebFetch(database *db.DB, taskID int64) actool.CoreTool {
	return &taskWebFetch{CoreTool: actool.NewWebFetch(actool.WebFetchConfig{}), db: database, taskID: taskID}
}

type taskWebFetch struct {
	actool.CoreTool
	db     *db.DB
	taskID int64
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
	client, cleanup, err := NewHTTPClient(t.db, t.taskID, 30*time.Second)
	if err != nil {
		return actool.Errorf("proxy de escopo indisponível: " + err.Error()), nil
	}
	defer cleanup()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, in.URL, nil)
	if err != nil {
		return actool.Errorf("URL inválida"), nil
	}
	req.Header.Set("User-Agent", "norma/0.4")
	resp, err := client.Do(req)
	if err != nil {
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
