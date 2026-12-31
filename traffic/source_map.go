package traffic

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"sort"
	"strings"

	"github.com/BaaRai/NeuroArtex/db"
)

const (
	// sourceMapScanLimit caps how many of a task's most-recent exchanges feed the
	// graph, so a very busy task cannot blow up memory. Truncation is reported.
	sourceMapScanLimit = 10000
	// sourceMapMaxBodyParse bounds how much of each HTML response we scan for links.
	sourceMapMaxBodyParse = 256 * 1024
)

// SourceMapNode is one captured route (host + normalized path template) or a host
// anchor in a task's traffic graph. Kind drives the on-canvas color/icon.
type SourceMapNode struct {
	ID       string   `json:"id"`                 // "host|template", or "host:<host>" for an anchor
	Kind     string   `json:"kind"`               // host | page | api | asset | doc
	Host     string   `json:"host"`               // hostname (no port)
	Template string   `json:"template,omitempty"` // normalized path; empty for a host anchor
	Label    string   `json:"label"`
	Methods  []string `json:"methods,omitempty"`
	Statuses []int    `json:"statuses,omitempty"`
	Count    int      `json:"count"`
	SampleID string   `json:"sample_id,omitempty"`
}

// SourceMapEdge connects two node ids. Rel: host (route belongs to host anchor),
// redirect (3xx Location), nav (Referer: dst was reached from src), link (src's
// HTML response links to dst).
type SourceMapEdge struct {
	Src string `json:"src"`
	Dst string `json:"dst"`
	Rel string `json:"rel"`
}

// SourceMapData is the whole graph for one task's captured traffic.
type SourceMapData struct {
	Nodes     []SourceMapNode `json:"nodes"`
	Edges     []SourceMapEdge `json:"edges"`
	Scanned   int             `json:"scanned"`
	Truncated bool            `json:"truncated"`
}

var sourceMapLinkRe = regexp.MustCompile(`(?i)(?:href|src|action)\s*=\s*["']([^"'<>\s]+)["']`)

// SourceMapForTask builds the "source map" of a task's captured traffic: one node
// per captured route, connected by navigation edges derived from redirects (3xx
// Location), Referer headers and links extracted from HTML responses, plus a host
// anchor every route hangs off. Edges are only emitted between routes that were
// actually captured, so the graph reflects observed traffic. Read-only.
func (t *Traffic) SourceMapForTask(ctx context.Context, taskID string) (SourceMapData, error) {
	if t == nil || t.db == nil {
		return SourceMapData{}, errors.New("traffic store not available")
	}
	taskID = strings.TrimSpace(taskID)
	if taskID == "" {
		return SourceMapData{}, errors.New("task id required")
	}

	const q = `SELECT e.id, COALESCE(e.url, ''), COALESCE(e.method, ''), COALESCE(e.status, 0), COALESCE(e.content_type, ''),
COALESCE(b.req_head, ''), COALESCE(b.resp_head, ''), substr(b.resp_body, 1, ?), COALESCE(b.resp_blob, '')
FROM exchanges e
LEFT JOIN exchange_bodies b ON b.id = e.id
WHERE e.task_id = ?
ORDER BY e.ts DESC, e.rowid DESC
LIMIT ?`

	rows, err := t.db.QueryContext(ctx, q, sourceMapMaxBodyParse+1, taskID, sourceMapScanLimit+1)
	if err != nil {
		return SourceMapData{}, err
	}
	defer rows.Close()

	type candidate struct{ src, dst, rel string }
	nodes := make(map[string]*sourceMapAcc)
	cands := make([]candidate, 0, 256)
	// Dedup edge candidates globally as they are found, so the buffer is bounded
	// by unique (src,dst,rel) triples instead of by raw per-page link counts.
	candSeen := map[string]bool{}
	addCand := func(src, dst, rel string) {
		if src == "" || dst == "" {
			return
		}
		k := src + "\x00" + dst + "\x00" + rel
		if candSeen[k] {
			return
		}
		candSeen[k] = true
		cands = append(cands, candidate{src: src, dst: dst, rel: rel})
	}
	scanned := 0
	truncated := false

	for rows.Next() {
		if scanned == sourceMapScanLimit {
			truncated = true
			break
		}
		var (
			id, rawURL, method, ctype, reqHead, respHead, respBlob string
			status                                                 int
			respBody                                               []byte
		)
		if err := rows.Scan(&id, &rawURL, &method, &status, &ctype, &reqHead, &respHead, &respBody, &respBlob); err != nil {
			return SourceMapData{}, err
		}
		scanned++

		base, perr := url.Parse(rawURL)
		if perr != nil || base == nil || base.Hostname() == "" {
			continue
		}
		host := strings.ToLower(base.Hostname())
		tmpl := db.TemplatePath(base.EscapedPath())
		selfID := host + "|" + tmpl

		acc := nodes[selfID]
		if acc == nil {
			acc = &sourceMapAcc{host: host, template: tmpl, sampleID: id, methods: map[string]bool{}, statuses: map[int]bool{}}
			nodes[selfID] = acc
		}
		acc.count++
		acc.methods[canonicalMethod(method)] = true
		if status > 0 {
			acc.statuses[status] = true
		}
		// Keep the most descriptive content-type seen (HTML wins) for kind inference.
		if ctype != "" && (acc.contentType == "" || strings.Contains(strings.ToLower(ctype), "html")) {
			acc.contentType = ctype
		}

		// Referer header -> this route (navigated here from there).
		if reqHead != "" {
			if _, reqHeaders := parseStoredRequestHead(reqHead); len(reqHeaders) > 0 {
				if ref := findHeaderValue(reqHeaders, "Referer"); ref != "" {
					if refID, ok := sourceMapResolve(base, ref); ok {
						addCand(refID, selfID, "nav")
					}
				}
			}
		}

		var respHeaders []HARHeader
		if respHead != "" {
			_, _, respHeaders = parseStoredResponseHead(respHead)
		}
		// 3xx Location -> redirect target.
		if status >= 300 && status < 400 {
			if loc := findHeaderValue(respHeaders, "Location"); loc != "" {
				if locID, ok := sourceMapResolve(base, loc); ok {
					addCand(selfID, locID, "redirect")
				}
			}
		}
		// Links in HTML responses -> linked routes. A body above the inline cap
		// spills to the blob store (resp_body keeps only an ~8 KiB preview), so
		// read the full decoded prefix from the blob when present, falling back to
		// the inline preview, exactly as signal_rows.go does.
		if strings.Contains(strings.ToLower(ctype), "html") {
			encoding := findHeaderValue(respHeaders, "Content-Encoding")
			var html []byte
			blobRead := false
			if respBlob != "" {
				html, blobRead = t.signalBlobPrefix(respBlob, encoding, sourceMapMaxBodyParse)
			}
			if (!blobRead || len(html) == 0) && len(respBody) > 0 {
				html = decodeSignalBodyPrefix(respBody, encoding, sourceMapMaxBodyParse)
			}
			for _, m := range sourceMapLinkRe.FindAllSubmatch(html, 512) {
				if linkID, ok := sourceMapResolve(base, string(m[1])); ok {
					addCand(selfID, linkID, "link")
				}
			}
		}
	}
	if err := rows.Err(); err != nil {
		return SourceMapData{}, err
	}

	out := SourceMapData{
		Nodes:     make([]SourceMapNode, 0, len(nodes)+4),
		Edges:     []SourceMapEdge{},
		Scanned:   scanned,
		Truncated: truncated,
	}
	hosts := map[string]bool{}
	for id, acc := range nodes {
		hosts[acc.host] = true
		out.Nodes = append(out.Nodes, SourceMapNode{
			ID:       id,
			Kind:     sourceMapKind(acc.contentType, acc.template),
			Host:     acc.host,
			Template: acc.template,
			Label:    acc.template,
			Methods:  sourceMapSortedStrings(acc.methods),
			Statuses: sourceMapSortedInts(acc.statuses),
			Count:    acc.count,
			SampleID: acc.sampleID,
		})
	}

	edgeSet := map[string]bool{}
	addEdge := func(src, dst, rel string) {
		if src == "" || dst == "" || src == dst {
			return
		}
		k := src + "\x00" + dst + "\x00" + rel
		if edgeSet[k] {
			return
		}
		edgeSet[k] = true
		out.Edges = append(out.Edges, SourceMapEdge{Src: src, Dst: dst, Rel: rel})
	}
	for host := range hosts {
		out.Nodes = append(out.Nodes, SourceMapNode{ID: "host:" + host, Kind: "host", Host: host, Label: host})
	}
	for id, acc := range nodes {
		addEdge(id, "host:"+acc.host, "host")
	}
	for _, c := range cands {
		if nodes[c.src] == nil || nodes[c.dst] == nil {
			continue
		}
		addEdge(c.src, c.dst, c.rel)
	}

	sort.Slice(out.Nodes, func(i, j int) bool { return out.Nodes[i].ID < out.Nodes[j].ID })
	sort.Slice(out.Edges, func(i, j int) bool {
		if out.Edges[i].Src != out.Edges[j].Src {
			return out.Edges[i].Src < out.Edges[j].Src
		}
		if out.Edges[i].Dst != out.Edges[j].Dst {
			return out.Edges[i].Dst < out.Edges[j].Dst
		}
		return out.Edges[i].Rel < out.Edges[j].Rel
	})
	return out, nil
}

type sourceMapAcc struct {
	host        string
	template    string
	sampleID    string
	contentType string
	methods     map[string]bool
	statuses    map[int]bool
	count       int
}

// sourceMapResolve resolves a Referer/Location/link reference (absolute or
// relative to base) to a "host|template" node id, or false when it is not an
// in-page http(s) route (mailto:, data:, fragment-only, missing host, ...).
func sourceMapResolve(base *url.URL, ref string) (string, bool) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return "", false
	}
	low := strings.ToLower(ref)
	for _, p := range []string{"#", "mailto:", "tel:", "javascript:", "data:", "blob:", "about:"} {
		if strings.HasPrefix(low, p) {
			return "", false
		}
	}
	var (
		u   *url.URL
		err error
	)
	if base != nil {
		u, err = base.Parse(ref)
	} else {
		u, err = url.Parse(ref)
	}
	if err != nil || u == nil {
		return "", false
	}
	if u.Scheme != "" && u.Scheme != "http" && u.Scheme != "https" {
		return "", false
	}
	host := strings.ToLower(u.Hostname())
	if host == "" {
		return "", false
	}
	return host + "|" + db.TemplatePath(u.EscapedPath()), true
}

// sourceMapKind classifies a route node for coloring: page (HTML), api (JSON/XML),
// asset (JS/CSS/image/font), or doc (anything else).
func sourceMapKind(contentType, template string) string {
	ct := strings.ToLower(contentType)
	switch {
	case strings.Contains(ct, "html"):
		return "page"
	// Asset types first: image/svg+xml contains "xml" and must not fall into the
	// json/xml -> api branch below.
	case strings.Contains(ct, "javascript"), strings.Contains(ct, "css"),
		strings.Contains(ct, "image/"), strings.Contains(ct, "font"),
		strings.Contains(ct, "octet-stream"):
		return "asset"
	case strings.Contains(ct, "json"), strings.Contains(ct, "xml"):
		return "api"
	}
	lt := strings.ToLower(template)
	for _, ext := range []string{".js", ".mjs", ".css", ".png", ".jpg", ".jpeg", ".gif", ".svg", ".webp", ".woff", ".woff2", ".ttf", ".ico", ".map"} {
		if strings.HasSuffix(lt, ext) {
			return "asset"
		}
	}
	return "doc"
}

func sourceMapSortedStrings(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func sourceMapSortedInts(m map[int]bool) []int {
	out := make([]int, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Ints(out)
	return out
}
