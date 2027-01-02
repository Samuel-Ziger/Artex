package server

import (
	"context"
	"net/http"
	"sort"
	"strings"

	"github.com/BaaRai/NeuroArtex/db"
	"github.com/BaaRai/NeuroArtex/traffic"
)

// This file makes the traffic source-map graph actionable. For one captured
// route (a graph node), it joins the three read-only passive layers the planner
// itself consults — surface (surface.go), passive signals (signals.go) and
// object-flow/IDOR candidates (producer_consumer.go) — on the node's normalized
// path template, maps those signals to the task specialists that handle them
// (mirroring agent.plannerSpecialistDirective), and lets the operator nudge the
// planner to focus on that route. The nudge only calls Task.NotifyHint: it never
// dispatches a specialist directly, so it adds no new dispatch capability — the
// planner still decides within its own scope and gating. It is the per-node
// sibling of triggerProxySessionAnalysis (proxy_session.go).
//
// The join key is reliable because the graph node template, the stored
// url_template column and these layers are all produced by db.TemplatePath
// (traffic.go:1294, surface.go:137, source_map.go:123).

// Per-node lookups pass each layer's MAX limit rather than 0, which would apply
// the smaller default caps and could truncate a selected route's data before the
// per-template filter runs. These mirror the traffic package's unexported
// surfaceMaxLimit / signalMaxLimit / pcMaxLimit.
const (
	graphSurfaceLimit    = 200
	graphSignalLimit     = 100
	graphObjectFlowLimit = 100
)

// routeSignalSummary carries only names, kinds and short descriptions for a
// route — never parameter, cookie or credential values — matching the
// no-secrets contract of the layers it is built from.
type routeSignalSummary struct {
	Host         string   `json:"host"`
	Template     string   `json:"template"`
	Methods      []string `json:"methods,omitempty"`
	Statuses     []int    `json:"statuses,omitempty"`
	ContentTypes []string `json:"content_types,omitempty"`
	QueryParams  []string `json:"query_params,omitempty"`
	BodyParams   []string `json:"body_params,omitempty"`
	AuthHeaders  []string `json:"auth_headers,omitempty"`
	PassiveKinds []string `json:"passive_kinds,omitempty"`
	ObjectFlow   []string `json:"object_flow,omitempty"`
}

// specialistSuggestion is one task specialist the route's signals point to, with
// a one-line reason. Keys are validated against db.TaskSpecialists so the UI
// never offers one the planner cannot dispatch.
type specialistSuggestion struct {
	Key    string `json:"key"`
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

type nodeSuggestResponse struct {
	NodeID      string                 `json:"node_id"`
	Host        string                 `json:"host,omitempty"`
	Template    string                 `json:"template,omitempty"`
	Actionable  bool                   `json:"actionable"`
	Signals     routeSignalSummary     `json:"signals"`
	Specialists []specialistSuggestion `json:"specialists"`
}

// parseGraphNodeID splits a source-map node id into host and template. Route
// nodes are "host|template" (traffic.SourceMapNode.ID); a host anchor is
// "host:<host>" and carries no template, so isRoute is false for it.
func parseGraphNodeID(nodeID string) (host, template string, isRoute bool) {
	if i := strings.IndexByte(nodeID, '|'); i >= 0 {
		return nodeID[:i], nodeID[i+1:], true
	}
	return "", "", false
}

// trafficGraphSuggest returns the specialists the signals on one route point to,
// plus the signals themselves. Read-only; lazily called when the operator
// selects a node in the graph.
func (s *Server) trafficGraphSuggest(w http.ResponseWriter, r *http.Request) {
	t, ok := s.m.Task(r.PathValue("id"))
	if !ok {
		writeErr(w, 404, "task not found")
		return
	}
	if s.m.traffic == nil {
		writeErr(w, 503, "a captura de tráfego está desligada")
		return
	}
	taskID, ok := proxyTaskID(t)
	if !ok {
		writeErr(w, 400, "sugestão de especialistas exige uma task com id numérico")
		return
	}
	node := strings.TrimSpace(r.URL.Query().Get("node"))
	if node == "" {
		writeErr(w, 400, "parâmetro 'node' obrigatório")
		return
	}
	host, template, isRoute := parseGraphNodeID(node)
	if !isRoute {
		writeJSON(w, 200, nodeSuggestResponse{NodeID: node, Actionable: false})
		return
	}
	sig := s.routeSignalsForNode(r.Context(), taskID, host, template)
	writeJSON(w, 200, nodeSuggestResponse{
		NodeID:      node,
		Host:        host,
		Template:    template,
		Actionable:  true,
		Signals:     sig,
		Specialists: suggestSpecialists(sig),
	})
}

// trafficGraphNudge wakes the planner with an operator hint focused on one route
// of the captured traffic. It does not dispatch: Task.NotifyHint records a
// trigger the planner reads and routes with its own directive and gating.
func (s *Server) trafficGraphNudge(w http.ResponseWriter, r *http.Request) {
	t, ok := s.m.Task(r.PathValue("id"))
	if !ok {
		writeErr(w, 404, "task not found")
		return
	}
	if s.m.traffic == nil {
		writeErr(w, 503, "a captura de tráfego está desligada")
		return
	}
	taskID, ok := proxyTaskID(t)
	if !ok {
		writeErr(w, 400, "cutucar o planner exige uma task com id numérico")
		return
	}
	node := strings.TrimSpace(r.URL.Query().Get("node"))
	if node == "" {
		writeErr(w, 400, "parâmetro 'node' obrigatório")
		return
	}
	host, template, isRoute := parseGraphNodeID(node)
	if !isRoute {
		writeErr(w, 400, "este nó é uma âncora de host, não uma rota")
		return
	}
	sig := s.routeSignalsForNode(r.Context(), taskID, host, template)
	specs := suggestSpecialists(sig)
	hint := composeNodeHint(sig, specs)
	t.NotifyHint("operator", []string{hint})
	// Record the nudge in the dispatch decision log: an operator hint wakes the
	// planner but does not itself dispatch, so each suggested specialist is logged
	// as "suggested" (not dispatched) with its routing reason.
	if len(specs) == 0 {
		s.logDispatchDecision(db.DispatchDecision{TaskID: taskID, Signal: hint, Outcome: "suggested", Reason: "cutucão do operador na rota; nenhum especialista sugerido", Source: "nudge"})
	}
	for _, sp := range specs {
		s.logDispatchDecision(db.DispatchDecision{TaskID: taskID, AgentKey: sp.Key, Signal: hint, Outcome: "suggested", Reason: "cutucão do operador: hint enviado ao planner, sem despacho automático — " + sp.Reason, Source: "nudge"})
	}
	writeJSON(w, 200, map[string]any{
		"ok":          true,
		"node_id":     node,
		"specialists": specs,
		"hint":        hint,
	})
}

// routeSignalsForNode joins the surface, signal and object-flow layers for one
// route of a task on the node's normalized template. Every layer is read-only
// and bounded; a layer that errors is skipped so a partial summary is still
// returned.
func (s *Server) routeSignalsForNode(ctx context.Context, taskID int64, host, template string) routeSignalSummary {
	sum := routeSignalSummary{Host: host, Template: template}
	tr := s.m.traffic
	if tr == nil {
		return sum
	}
	tasks := []int64{taskID}

	// Surface: method/status/param/auth/content-type NAMES for this template.
	if surf, err := tr.SurfaceForTasks(ctx, host, graphSurfaceLimit, tasks); err == nil {
		methods := map[string]bool{}
		statuses := map[int]bool{}
		cts := map[string]bool{}
		qp := map[string]bool{}
		bp := map[string]bool{}
		auth := map[string]bool{}
		for _, rt := range surf.Routes {
			if rt.Template != template {
				continue
			}
			if rt.Method != "" {
				methods[rt.Method] = true
			}
			for _, st := range rt.Statuses {
				statuses[st] = true
			}
			for _, c := range rt.ContentTypes {
				cts[c] = true
			}
			for _, p := range rt.QueryParams {
				qp[p] = true
			}
			for _, p := range rt.BodyParams {
				bp[p] = true
			}
			for _, a := range rt.AuthHeaders {
				auth[a] = true
			}
		}
		sum.Methods = sortedKeys(methods)
		sum.Statuses = sortedInts(statuses)
		sum.ContentTypes = sortedKeys(cts)
		sum.QueryParams = sortedKeys(qp)
		sum.BodyParams = sortedKeys(bp)
		sum.AuthHeaders = sortedKeys(auth)
	}

	// Passive signals (weak_jwt, cors_misconfig, secret_leak, reflected_param…).
	// A host-level signal (empty template) is kept too, as it applies to the route.
	if rep, err := tr.SignalsForTasks(ctx, traffic.SignalOptions{Host: host, Limit: graphSignalLimit}, tasks); err == nil {
		kinds := map[string]bool{}
		for _, sg := range rep.Signals {
			if sg.Template != "" && sg.Template != template {
				continue
			}
			if sg.Kind != "" {
				kinds[sg.Kind] = true
			}
		}
		sum.PassiveKinds = sortedKeys(kinds)
	}

	// Object-flow / IDOR candidates touching this route (as producer or consumer).
	if of, err := tr.ObjectFlowForTasks(ctx, host, graphObjectFlowLimit, tasks); err == nil {
		var flows []string
		seen := map[string]bool{}
		for _, c := range of.Candidates {
			if !routeMatchesTemplate(c.ProducerRoute, template) && !routeMatchesTemplate(c.ConsumerRoute, template) {
				continue
			}
			line := c.Kind
			if c.IDField != "" {
				line += " · id=" + c.IDField
			}
			if len(c.UntestedActors) > 0 {
				line += " · atores não testados: " + strings.Join(c.UntestedActors, ",")
			}
			if seen[line] {
				continue
			}
			seen[line] = true
			flows = append(flows, line)
		}
		sum.ObjectFlow = flows
	}
	return sum
}

// suggestSpecialists maps the signals on a route to task specialists, mirroring
// the planner's own signal→specialist routing (agent.plannerSpecialistDirective).
// Advisory only: the nudge wakes the planner, which re-derives and decides.
func suggestSpecialists(sig routeSignalSummary) []specialistSuggestion {
	var out []specialistSuggestion
	seen := map[string]bool{}
	add := func(key, reason string) {
		if key == "" || seen[key] {
			return
		}
		spec, ok := db.FindTaskSpecialist(key)
		if !ok {
			return
		}
		seen[key] = true
		out = append(out, specialistSuggestion{Key: key, Name: spec.Name, Reason: reason})
	}

	if len(sig.ObjectFlow) > 0 {
		add("owasp_a01", "candidato de object-flow/IDOR entre identidades nesta rota")
		add("logica_negocio", "fluxo produtor→consumidor de objeto a testar entre contas")
	}
	if hasKind(sig.PassiveKinds, "secret", "leak") {
		add("exposicao_pii", "sinal passivo de vazamento de segredo/credencial")
	}
	if hasKind(sig.PassiveKinds, "jwt", "cookie", "session") {
		add("owasp_a07", "sinal de sessão/JWT/cookie fraco")
	}
	if hasKind(sig.PassiveKinds, "cors") {
		add("owasp_a02", "CORS/configuração de segurança suspeita")
	}
	if hasKind(sig.PassiveKinds, "reflect") {
		add("owasp_a05", "parâmetro refletido (injeção/XSS)")
	}
	if hasParamHint(sig, "file", "path", "filename", "filepath", "folder", "dir", "template", "include", "document", "download", "upload") {
		add("path_traversal", "parâmetro que parece referenciar arquivo/caminho")
	}
	if isAPIish(sig) {
		add("js_apis", "superfície de API com parâmetros capturados")
	}
	if len(sig.AuthHeaders) > 0 {
		add("owasp_a01", "rota autenticada — testar separação entre contas")
	}
	if hasStateChangingMethod(sig.Methods) {
		add("logica_negocio", "operação que altera estado")
	}
	// Never a dead end: a captured route with params still gets the API specialist.
	if len(out) == 0 && (len(sig.QueryParams) > 0 || len(sig.BodyParams) > 0) {
		add("js_apis", "rota com parâmetros capturados")
	}
	if len(out) > 6 {
		out = out[:6]
	}
	return out
}

// composeNodeHint builds the operator hint sent to the planner. It names the
// route and the concrete signals in the vocabulary the planner's directive
// understands, so the planner can route to the right specialist.
func composeNodeHint(sig routeSignalSummary, specs []specialistSuggestion) string {
	route := strings.TrimSpace(sig.Host + sig.Template)
	methods := "qualquer método"
	if len(sig.Methods) > 0 {
		methods = strings.Join(sig.Methods, "/")
	}
	var b strings.Builder
	b.WriteString("O operador marcou a rota " + methods + " " + route +
		" no mapa de origem do tráfego capturado pelo navegador e pediu foco nela. ")
	var facts []string
	if len(sig.QueryParams) > 0 {
		facts = append(facts, "query params: "+strings.Join(sig.QueryParams, ", "))
	}
	if len(sig.BodyParams) > 0 {
		facts = append(facts, "body params: "+strings.Join(sig.BodyParams, ", "))
	}
	if len(sig.AuthHeaders) > 0 {
		facts = append(facts, "autenticação: "+strings.Join(sig.AuthHeaders, ", "))
	}
	if len(sig.PassiveKinds) > 0 {
		facts = append(facts, "sinais passivos: "+strings.Join(sig.PassiveKinds, ", "))
	}
	if len(sig.ObjectFlow) > 0 {
		facts = append(facts, "object-flow/IDOR: "+strings.Join(sig.ObjectFlow, "; "))
	}
	if len(facts) > 0 {
		b.WriteString("Sinais observados nesta rota — " + strings.Join(facts, " · ") + ". ")
	} else {
		b.WriteString("Nenhum sinal passivo rico ainda; trate como superfície a explorar. ")
	}
	if len(specs) > 0 {
		keys := make([]string, 0, len(specs))
		for _, sp := range specs {
			keys = append(keys, sp.Key)
		}
		b.WriteString("Correlacione surface/object-flow/signals desta rota e, havendo sinal concreto, intenção e ativos vinculados, " +
			"despache o especialista adequado (sugestão: " + strings.Join(keys, ", ") + "). ")
	} else {
		b.WriteString("Correlacione surface/object-flow/signals desta rota e decida o especialista adequado se houver sinal. ")
	}
	b.WriteString("Mantenha o escopo autorizado e um orçamento pequeno.")
	return b.String()
}

func hasKind(kinds []string, want ...string) bool {
	for _, k := range kinds {
		lk := strings.ToLower(k)
		for _, w := range want {
			if strings.Contains(lk, w) {
				return true
			}
		}
	}
	return false
}

// hasParamHint reports whether any captured query/body parameter name contains a
// token equal to one of names. It tokenizes on non-alphanumeric boundaries and
// compares whole tokens (case-insensitive), so "file_path"/"dir" match but
// "profile"/"redirect"/"pagesize" do not.
func hasParamHint(sig routeSignalSummary, names ...string) bool {
	want := make(map[string]bool, len(names))
	for _, n := range names {
		want[n] = true
	}
	check := func(ps []string) bool {
		for _, p := range ps {
			for _, tok := range splitParamTokens(p) {
				if want[tok] {
					return true
				}
			}
		}
		return false
	}
	return check(sig.QueryParams) || check(sig.BodyParams)
}

func splitParamTokens(p string) []string {
	return strings.FieldsFunc(strings.ToLower(strings.TrimSpace(p)), func(r rune) bool {
		return !((r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'))
	})
}

func isAPIish(sig routeSignalSummary) bool {
	for _, c := range sig.ContentTypes {
		if strings.Contains(strings.ToLower(c), "json") {
			return true
		}
	}
	if len(sig.QueryParams) > 0 || len(sig.BodyParams) > 0 {
		return strings.Contains(strings.ToLower(sig.Template), "api")
	}
	return false
}

func hasStateChangingMethod(methods []string) bool {
	for _, m := range methods {
		switch strings.ToUpper(m) {
		case "POST", "PUT", "PATCH", "DELETE":
			return true
		}
	}
	return false
}

func sortedKeys(m map[string]bool) []string {
	if len(m) == 0 {
		return nil
	}
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func sortedInts(m map[int]bool) []int {
	if len(m) == 0 {
		return nil
	}
	out := make([]int, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Ints(out)
	return out
}

// routeMatchesTemplate reports whether an object-flow candidate route refers to
// the given template. ProducerRoute/ConsumerRoute are "METHOD /template"
// (producer_consumer.go), so the path part is compared for EXACT equality — the
// same join the surface and signal layers use — never a substring test, which
// would attach every candidate to the root template "/".
func routeMatchesTemplate(route, template string) bool {
	route = strings.TrimSpace(route)
	template = strings.TrimSpace(template)
	if route == "" || template == "" {
		return false
	}
	if i := strings.IndexByte(route, ' '); i >= 0 {
		route = route[i+1:]
	}
	return route == template
}
