package server

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/BaaRai/NeuroArtex/agent"
	"github.com/BaaRai/NeuroArtex/scopenet"
	actool "github.com/Autumn-27/norma/tool"
)

type archiveRoute struct {
	Route        string   `json:"rota_normalizada"`
	Family       string   `json:"familia"`
	Capture      string   `json:"captura_antiga"`
	Digest       string   `json:"digest_cdx"`
	ArchiveHash  string   `json:"hash_fonte_antiga"`
	CurrentHash  string   `json:"hash_fonte_atual,omitempty"`
	OldParams    []string `json:"parametros_antigos,omitempty"`
	NewParams    []string `json:"parametros_atuais,omitempty"`
	Change       string   `json:"tipo_mudanca"`
	Verification string   `json:"verificacao_atual"`
	Confidence   string   `json:"confianca"`
	NextTest     string   `json:"proximo_teste"`
}

var apiPathPattern = regexp.MustCompile(`(?i)["'\x60](/(?:api|graphql|rest|v[0-9]+)(?:/[a-z0-9_.$:{}-]+){0,12}/?(?:\?[a-z0-9_=&%.-]{1,120})?)["'\x60]`)
var scriptSrcPattern = regexp.MustCompile(`(?i)<script[^>]+src\s*=\s*["']([^"']+)["']`)
var dynamicSegmentPattern = regexp.MustCompile(`(?i)^(?:[0-9]+|[0-9a-f]{16,}|[0-9a-f]{8}-[0-9a-f-]{27,})$`)
var versionSegmentPattern = regexp.MustCompile(`^v[0-9]+$`)

func normalizeArchivedRoute(raw string) (string, string) {
	path := strings.SplitN(strings.TrimSpace(raw), "?", 2)[0]
	if path == "" || path[0] != '/' {
		return "", ""
	}
	parts := strings.Split(strings.ToLower(path), "/")
	for i, part := range parts {
		if dynamicSegmentPattern.MatchString(part) {
			parts[i] = "{id}"
		}
	}
	normalized := strings.TrimSuffix(strings.Join(parts, "/"), "/")
	if normalized == "" {
		normalized = "/"
	}
	for i, part := range parts {
		if versionSegmentPattern.MatchString(part) {
			parts[i] = "v*"
		}
	}
	family := strings.TrimSuffix(strings.Join(parts, "/"), "/")
	if family == "" {
		family = "/"
	}
	return normalized, family
}

func extractedAPIRoutes(body []byte) map[string]string {
	out := map[string]string{}
	for _, match := range apiPathPattern.FindAllSubmatch(body, 1000) {
		route, family := normalizeArchivedRoute(string(match[1]))
		if route != "" {
			out[route] = family
		}
	}
	return out
}

func extractedAPIParameters(body []byte) map[string][]string {
	out := map[string][]string{}
	for _, match := range apiPathPattern.FindAllSubmatch(body, 1000) {
		raw := string(match[1])
		parts := strings.SplitN(raw, "?", 2)
		if len(parts) != 2 {
			continue
		}
		route, _ := normalizeArchivedRoute(raw)
		values, err := url.ParseQuery(parts[1])
		if err != nil {
			continue
		}
		seen := map[string]bool{}
		for _, key := range out[route] {
			seen[key] = true
		}
		for key := range values {
			if key != "" && !seen[key] {
				out[route] = append(out[route], key)
				seen[key] = true
			}
		}
	}
	for route := range out {
		sort.Strings(out[route])
	}
	return out
}

func sameStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func archiveHTTPClient() *http.Client {
	return &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) > 3 {
			return http.ErrUseLastResponse
		}
		host := strings.ToLower(req.URL.Hostname())
		if host != "web.archive.org" && host != "archive.org" {
			return http.ErrUseLastResponse
		}
		return nil
	}}
}

func archiveRead(ctx context.Context, client *http.Client, rawURL string, maxBytes int64) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("User-Agent", "ARTEX-ArchiveDiff/1.0")
	resp, err := client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, resp.StatusCode, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, resp.StatusCode, err
	}
	if int64(len(data)) > maxBytes {
		return nil, resp.StatusCode, fmt.Errorf("resposta excede %d bytes", maxBytes)
	}
	return data, resp.StatusCode, nil
}

func archiveCDX(ctx context.Context, client *http.Client, host string) ([][]string, error) {
	params := url.Values{}
	params.Set("url", host+"/*")
	params.Set("output", "json")
	params.Set("fl", "timestamp,original,mimetype,statuscode,digest")
	params.Set("collapse", "timestamp:4")
	params.Set("limit", "80")
	params.Add("filter", "statuscode:200")
	params.Add("filter", "mimetype:text/html")
	data, _, err := archiveRead(ctx, client, "https://web.archive.org/cdx/search/cdx?"+params.Encode(), 1024*1024)
	if err != nil {
		return nil, err
	}
	var rows [][]string
	if err = json.Unmarshal(data, &rows); err != nil {
		return nil, err
	}
	if len(rows) < 2 {
		return nil, nil
	}
	if strings.Join(rows[0], ",") != "timestamp,original,mimetype,statuscode,digest" {
		return nil, fmt.Errorf("campos CDX inesperados")
	}
	return rows[1:], nil
}

func representativeCaptures(rows [][]string, max int) [][]string {
	if max <= 1 {
		if len(rows) == 0 {
			return nil
		}
		return rows[len(rows)-1:]
	}
	if len(rows) <= max {
		return rows
	}
	selected := make([][]string, 0, max)
	for i := 0; i < max; i++ {
		selected = append(selected, rows[i*(len(rows)-1)/(max-1)])
	}
	return selected
}

func historicalJSURLs(html []byte, pageURL, host string) []string {
	base, err := url.Parse(pageURL)
	if err != nil {
		return nil
	}
	out := []string{}
	seen := map[string]bool{}
	for _, match := range scriptSrcPattern.FindAllSubmatch(html, 30) {
		ref, e := url.Parse(string(match[1]))
		if e != nil {
			continue
		}
		u := base.ResolveReference(ref)
		if u.Hostname() != host || !strings.EqualFold(u.Host, base.Host) || (u.Scheme != "http" && u.Scheme != "https") || seen[u.String()] {
			continue
		}
		seen[u.String()] = true
		out = append(out, u.String())
		if len(out) == 3 {
			break
		}
	}
	return out
}

func hashContent(data []byte) string { sum := sha256.Sum256(data); return fmt.Sprintf("%x", sum) }

func (s *Server) toolArchiveAPIDiff() actool.CoreTool {
	return roTool("compare_archive_api_history", "Consulta CDX e compara rotas extraídas de poucas capturas HTML/JS com até seis fontes atuais do mesmo host autorizado. HEAD atual é apenas sinal de existência, não confirmação de vulnerabilidade.",
		objSchema(map[string]any{
			"dispatch_id":         map[string]any{"type": "integer"},
			"current_source_urls": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "URLs atuais de HTML/JS do host do ativo, até seis"},
			"max_captures":        map[string]any{"type": "integer", "description": "De 1 a 4, padrão 3"},
			"verify_head":         map[string]any{"type": "boolean", "description": "Fazer HEAD pontual em até quatro rotas antigas do mesmo host"},
		}, "dispatch_id", "current_source_urls"), s.compareArchiveAPIHistory)
}

func (s *Server) compareArchiveAPIHistory(ctx context.Context, in json.RawMessage) (actool.Result, error) {
	var req struct {
		DispatchID        int64    `json:"dispatch_id"`
		CurrentSourceURLs []string `json:"current_source_urls"`
		MaxCaptures       int      `json:"max_captures"`
		VerifyHEAD        bool     `json:"verify_head"`
	}
	if err := json.Unmarshal(in, &req); err != nil {
		return actool.Errorf(err.Error()), nil
	}
	if req.MaxCaptures == 0 {
		req.MaxCaptures = 3
	}
	if req.MaxCaptures < 1 || req.MaxCaptures > 4 || len(req.CurrentSourceURLs) < 1 || len(req.CurrentSourceURLs) > 6 {
		return actool.Errorf("limites: 1–4 capturas e 1–6 fontes atuais"), nil
	}
	dispatch, err := s.m.PG().TaskSpecialistDispatchByID(req.DispatchID)
	if err != nil || dispatch.AgentKey != "diff_historico_js" {
		return actool.Errorf("despacho de diff inválido"), nil
	}
	if run := agent.RunInfoFrom(ctx); run.AgentKey != dispatch.AgentKey {
		return actool.Errorf("despacho pertence a outro agente"), nil
	}
	if len(dispatch.AssetIDs) != 1 {
		return actool.Errorf("diff histórico exige um ativo por despacho"), nil
	}
	t, ok := s.m.Task(strconv.FormatInt(dispatch.TaskID, 10))
	if !ok || t.Paused || t.Queued || isTerminalStatus(t.lifecycleSnapshot().Status) {
		return actool.Errorf("tarefa indisponível"), nil
	}
	var assetURL, assetDomain string
	err = s.m.PG().QueryRow(`SELECT COALESCE(url,''),COALESCE(domain,'') FROM assets WHERE id=$1 AND $2=ANY(task_ids)`, dispatch.AssetIDs[0], dispatch.TaskID).Scan(&assetURL, &assetDomain)
	if err != nil {
		return actool.Errorf("ativo fora da tarefa"), nil
	}
	assetOrigin, parseErr := url.Parse(assetURL)
	if parseErr != nil || assetOrigin.Hostname() == "" {
		assetOrigin = &url.URL{Scheme: "https", Host: strings.ToLower(strings.TrimSpace(assetDomain))}
	}
	host := strings.ToLower(assetOrigin.Hostname())
	if host == "" {
		return actool.Errorf("ativo sem host"), nil
	}
	if assetOrigin.Scheme != "http" && assetOrigin.Scheme != "https" {
		return actool.Errorf("esquema do ativo inválido"), nil
	}
	currentClient, cleanup, err := scopenet.NewHTTPClient(s.m.PG(), dispatch.TaskID, 15*time.Second)
	if err != nil {
		return actool.Errorf("proxy de escopo indisponível: " + err.Error()), nil
	}
	defer cleanup()
	currentClient.CheckRedirect = func(req *http.Request, via []*http.Request) error { return http.ErrUseLastResponse }
	current := map[string]string{}
	currentHashes := map[string]string{}
	currentParams := map[string][]string{}
	errorsOut := []string{}
	for _, raw := range req.CurrentSourceURLs {
		u, e := url.Parse(raw)
		if e != nil || u.Scheme != assetOrigin.Scheme || !strings.EqualFold(u.Host, assetOrigin.Host) {
			return actool.Errorf("fonte atual fora do host autorizado"), nil
		}
		body, _, e := archiveRead(ctx, currentClient, u.String(), 2*1024*1024)
		if e != nil {
			errorsOut = append(errorsOut, "fonte atual "+u.String()+": "+e.Error())
			continue
		}
		hash := hashContent(body)
		for route, family := range extractedAPIRoutes(body) {
			current[route] = family
			currentHashes[route] = hash
		}
		for route, params := range extractedAPIParameters(body) {
			currentParams[route] = params
		}
	}
	archiveClient := archiveHTTPClient()
	rows, err := archiveCDX(ctx, archiveClient, host)
	if err != nil {
		return jsonResult(map[string]any{"asset_id": dispatch.AssetIDs[0], "host": host, "errors": append(errorsOut, "CDX: "+err.Error()), "differences": []archiveRoute{}})
	}
	rows = representativeCaptures(rows, req.MaxCaptures)
	historical := map[string]archiveRoute{}
	for _, row := range rows {
		if len(row) != 5 {
			continue
		}
		u, e := url.Parse(row[1])
		if e != nil || !strings.EqualFold(u.Host, assetOrigin.Host) {
			continue
		}
		stamp := row[0]
		if len(stamp) != 14 {
			continue
		}
		prefix := "https://web.archive.org/web/" + stamp + "id_/"
		body, _, e := archiveRead(ctx, archiveClient, prefix+u.String(), 2*1024*1024)
		if e != nil {
			errorsOut = append(errorsOut, "captura "+stamp+": "+e.Error())
			continue
		}
		sources := [][]byte{body}
		hashes := []string{hashContent(body)}
		for _, scriptURL := range historicalJSURLs(body, u.String(), host) {
			js, _, readErr := archiveRead(ctx, archiveClient, prefix+scriptURL, 2*1024*1024)
			if readErr == nil {
				sources = append(sources, js)
				hashes = append(hashes, hashContent(js))
			}
		}
		for i, source := range sources {
			params := extractedAPIParameters(source)
			for route, family := range extractedAPIRoutes(source) {
				if _, exists := historical[route]; exists {
					continue
				}
				historical[route] = archiveRoute{Route: route, Family: family, Capture: stamp, Digest: row[4], ArchiveHash: hashes[i], OldParams: params[route], Confidence: "estatico", Verification: "nao_verificado"}
			}
		}
	}
	diffs := make([]archiveRoute, 0, len(historical)+len(current))
	heads := 0
	for route, entry := range historical {
		if _, exists := current[route]; exists {
			if !sameStrings(entry.OldParams, currentParams[route]) {
				entry.Change = "alteracao_parametro"
				entry.NewParams = currentParams[route]
				entry.CurrentHash = currentHashes[route]
				entry.Verification = "observada_na_fonte_atual"
				entry.NextTest = "Verificar se os parâmetros mudaram a regra do servidor com contas e objetos próprios."
				diffs = append(diffs, entry)
			}
			continue
		}
		entry.Change = "removida_do_cliente"
		for currentRoute, family := range current {
			if family == entry.Family && currentRoute != route {
				entry.Change = "versao_antiga_possivelmente_ativa"
				entry.CurrentHash = currentHashes[currentRoute]
				break
			}
		}
		entry.NextTest = "Verificar com conta e objeto próprios se a rota histórica responde hoje e aplica a mesma regra da rota atual."
		if req.VerifyHEAD && heads < 4 {
			heads++
			probeURL := assetOrigin.Scheme + "://" + assetOrigin.Host + route
			request, e := http.NewRequestWithContext(ctx, http.MethodHead, probeURL, nil)
			if e == nil {
				if response, e := currentClient.Do(request); e == nil {
					entry.Verification = fmt.Sprintf("HEAD %d (não confirma vulnerabilidade)", response.StatusCode)
					response.Body.Close()
				} else {
					entry.Verification = "HEAD falhou: " + e.Error()
				}
			}
		}
		diffs = append(diffs, entry)
	}
	for route, family := range current {
		if _, exists := historical[route]; !exists {
			diffs = append(diffs, archiveRoute{Route: route, Family: family, CurrentHash: currentHashes[route], Change: "nova_no_cliente", Confidence: "estatico", Verification: "observada_na_fonte_atual", NextTest: "Avaliar se a mudança cria uma hipótese de teste específica."})
		}
	}
	sort.Slice(diffs, func(i, j int) bool { return diffs[i].Route < diffs[j].Route })
	if len(diffs) > 100 {
		diffs = diffs[:100]
		errorsOut = append(errorsOut, "resultado limitado a 100 diferenças")
	}
	return jsonResult(map[string]any{"asset_id": dispatch.AssetIDs[0], "host": host, "captures_selected": len(rows), "historical_routes": len(historical), "current_routes": len(current), "differences": diffs, "errors": errorsOut})
}
