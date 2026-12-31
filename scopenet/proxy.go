// Package scopenet provides a task-scoped HTTP proxy reachable from a network
// namespace through a Unix socket. The namespace has no direct network route.
package scopenet

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/BaaRai/NeuroArtex/db"
	"github.com/BaaRai/NeuroArtex/sandbox"
)

// Proxy serves one task. Its Unix socket must be the only network bridge mounted
// into the sandbox running an external tool.
type Proxy struct {
	SocketPath string
	dir        string
	listener   net.Listener
	server     *http.Server
	once       sync.Once
}

// New starts a proxy for a task. Missing task allow rules fail closed.
func New(database *db.DB, taskID int64) (*Proxy, error) {
	if database == nil || taskID <= 0 {
		return nil, errors.New("proxy de escopo exige banco e tarefa")
	}
	headers, err := database.TaskRequiredHeaders(taskID)
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "artex-scope-")
	if err != nil {
		return nil, err
	}
	if err = os.Chmod(dir, 0700); err != nil {
		_ = os.RemoveAll(dir)
		return nil, err
	}
	path := dir + "/proxy.sock"
	listener, err := net.Listen("unix", path)
	if err != nil {
		_ = os.RemoveAll(dir)
		return nil, err
	}
	if err = os.Chmod(path, 0600); err != nil {
		_ = listener.Close()
		_ = os.RemoveAll(dir)
		return nil, err
	}
	p := &Proxy{SocketPath: path, dir: dir, listener: listener}
	p.server = &http.Server{Handler: &scopedHandler{db: database, taskID: taskID, requiredHeaders: headers}, ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = p.server.Serve(listener) }()
	return p, nil
}

func (p *Proxy) Close() error {
	if p == nil {
		return nil
	}
	var err error
	p.once.Do(func() {
		err = p.server.Close()
		_ = p.listener.Close()
		_ = os.RemoveAll(p.dir)
	})
	return err
}

type scopedHandler struct {
	db              *db.DB
	taskID          int64
	requiredHeaders []db.TaskRequiredHeader
	inspectURL      bool
	never           []netip.Prefix
}

func (h *scopedHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodConnect {
		h.connect(w, r)
		return
	}
	if r.URL == nil || !r.URL.IsAbs() || (r.URL.Scheme != "http" && r.URL.Scheme != "https") || r.URL.User != nil {
		http.Error(w, "URL de proxy inválida", http.StatusBadRequest)
		return
	}
	if !sameAuthority(r.Host, r.URL.Host) {
		w.Header().Set("X-Artex-Scope-Denied", "1")
		http.Error(w, "Host divergente do alvo autorizado", http.StatusForbidden)
		return
	}
	ip, err := h.authorize(r.Context(), r.URL, false)
	if err != nil {
		w.Header().Set("X-Artex-Scope-Denied", "1")
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	}
	port := r.URL.Port()
	if port == "" {
		if r.URL.Scheme == "https" {
			port = "443"
		} else {
			port = "80"
		}
	}
	addr := net.JoinHostPort(ip.String(), port)
	transport := &http.Transport{
		Proxy: nil,
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{Timeout: 10 * time.Second}).DialContext(ctx, network, addr)
		},
		DisableKeepAlives:     true,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 60 * time.Second,
	}
	defer transport.CloseIdleConnections()
	req := r.Clone(r.Context())
	req.RequestURI = ""
	req.Header.Del("Proxy-Authorization")
	req.Header.Del("Proxy-Connection")
	removeHopHeaders(req.Header)
	for _, header := range h.requiredHeaders {
		req.Header.Set(header.Name, header.Value)
	}
	resp, err := transport.RoundTrip(req)
	if err != nil {
		http.Error(w, "falha na conexão com o alvo", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	removeHopHeaders(resp.Header)
	for k, values := range resp.Header {
		for _, value := range values {
			w.Header().Add(k, value)
		}
	}
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}

func (h *scopedHandler) connect(w http.ResponseWriter, r *http.Request) {
	// CONNECT (including HTTPS and arbitrary TCP) is opaque to this proxy.
	// A required header cannot be proven on every tunneled request.
	if len(h.requiredHeaders) > 0 {
		w.Header().Set("X-Artex-Header-Denied", "1")
		http.Error(w, "CONNECT indisponível: cabeçalhos obrigatórios não podem ser garantidos no túnel", http.StatusForbidden)
		return
	}
	host, port, err := net.SplitHostPort(r.Host)
	if err != nil || host == "" || !validPort(port) {
		http.Error(w, "destino CONNECT inválido", http.StatusBadRequest)
		return
	}
	u := &url.URL{Scheme: "https", Host: r.Host, Path: "/"}
	ip, err := h.authorize(r.Context(), u, true)
	if err != nil {
		w.Header().Set("X-Artex-Scope-Denied", "1")
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	}
	remote, err := (&net.Dialer{Timeout: 10 * time.Second}).DialContext(r.Context(), "tcp", net.JoinHostPort(ip.String(), port))
	if err != nil {
		http.Error(w, "falha na conexão com o alvo", http.StatusBadGateway)
		return
	}
	hijacker, ok := w.(http.Hijacker)
	if !ok {
		_ = remote.Close()
		http.Error(w, "CONNECT indisponível", http.StatusInternalServerError)
		return
	}
	client, _, err := hijacker.Hijack()
	if err != nil {
		_ = remote.Close()
		return
	}
	defer client.Close()
	defer remote.Close()
	if _, err = io.WriteString(client, "HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil {
		return
	}
	_ = client.SetDeadline(time.Now().Add(5 * time.Minute))
	_ = remote.SetDeadline(time.Now().Add(5 * time.Minute))
	go func() {
		_, _ = io.Copy(remote, client)
		if c, ok := remote.(*net.TCPConn); ok {
			_ = c.CloseWrite()
		}
	}()
	_, _ = io.Copy(client, remote)
}

func (h *scopedHandler) authorize(ctx context.Context, u *url.URL, tunnel bool) (net.IP, error) {
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if host == "" || !validPortOrEmpty(u.Port()) {
		return nil, errors.New("alvo inválido")
	}
	if h.inspectURL && tunnel {
		return nil, errors.New("túnel não autorizado para WebFetch")
	}
	global, err := h.db.ListAssetInterceptRules()
	if err != nil {
		return nil, errors.New("falha ao verificar escopo global")
	}
	taskBlocks, taskAllows, err := h.db.Assets().TaskInterceptRulesSplit(h.taskID)
	if err != nil {
		return nil, errors.New("falha ao verificar escopo da tarefa")
	}
	blocks := append(global, taskBlocks...)
	if !enabledRule(taskAllows) {
		return nil, errors.New("tarefa sem alvos autorizados")
	}
	if h.inspectURL {
		// Only the trusted HTTP client can inspect the path on every RoundTrip.
		// Keep URL rules out of the legacy byte-string matcher after applying
		// the stricter path policy, so an encoded spelling cannot bypass it.
		if err := checkInspectedURLBlocks(blocks, u); err != nil {
			return nil, err
		}
		blocks = withoutURLRules(blocks)
	} else if blockedByURLRule(blocks, host) {
		// Sockets and HTTPS CONNECT cannot see paths; preserve their host-wide
		// denial for exact_url and all-network denial for fuzzy_url.
		return nil, errors.New("destino bloqueado por regra de URL")
	}
	if tunnel && urlRule(taskAllows) {
		return nil, errors.New("CONNECT bloqueado por regra de URL; use ferramenta HTTP com inspeção de caminho")
	}
	var domains, ips []string
	if parsed := net.ParseIP(host); parsed != nil {
		ips = append(ips, parsed.String())
	} else {
		domains = append(domains, host)
	}
	if decision := db.EvaluateAssetGate(blocks, taskAllows, domains, ips, []string{u.String()}); !decision.Allowed {
		return nil, errors.New("destino fora do escopo da tarefa")
	}
	resolved, err := resolveHost(ctx, host)
	if err != nil {
		return nil, errors.New("não foi possível resolver o destino")
	}
	for _, ip := range resolved {
		if h.inspectURL && inspectedIPCheck(ctx, h.taskID, u, ip, h.never) != nil {
			continue
		}
		if ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsUnspecified() || ip.IsMulticast() {
			continue
		}
		if decision := db.EvaluateAssetGate(blocks, nil, nil, []string{ip.String()}, nil); decision.Allowed {
			return ip, nil
		}
	}
	return nil, errors.New("endereço resolvido bloqueado")
}

func inspectedIPCheck(ctx context.Context, taskID int64, u *url.URL, ip net.IP, never []netip.Prefix) error {
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	var domains, cidrs []string
	if addr, err := netip.ParseAddr(host); err == nil {
		bits := 128
		if addr.Unmap().Is4() {
			bits = 32
		}
		cidrs = []string{netip.PrefixFrom(addr.Unmap(), bits).String()}
	} else {
		domains = []string{"=" + host}
	}
	policy, err := sandbox.NewEgressPolicy(strconv.FormatInt(taskID, 10), domains, cidrs, nil)
	if err != nil {
		return err
	}
	policy.Never = never
	addr, ok := netip.AddrFromSlice(ip)
	if !ok {
		return errors.New("IP inválido")
	}
	return policy.CheckURLPinned(ctx, u.String(), addr.Unmap())
}

func resolveHost(ctx context.Context, host string) ([]net.IP, error) {
	if ip := net.ParseIP(host); ip != nil {
		return []net.IP{ip}, nil
	}
	addrs, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, err
	}
	out := make([]net.IP, 0, len(addrs))
	for _, addr := range addrs {
		out = append(out, addr.IP)
	}
	return out, nil
}

func enabledRule(rules []db.AssetInterceptRule) bool {
	for _, rule := range rules {
		if rule.Enabled {
			return true
		}
	}
	return false
}

func urlRule(rules []db.AssetInterceptRule) bool {
	for _, rule := range rules {
		if rule.Enabled && (rule.Kind == "exact_url" || rule.Kind == "fuzzy_url") {
			return true
		}
	}
	return false
}

func blockedByURLRule(rules []db.AssetInterceptRule, host string) bool {
	host = db.CanonicalInterceptDomain(host)
	for _, rule := range rules {
		if !rule.Enabled {
			continue
		}
		switch rule.Kind {
		case "fuzzy_url":
			return true
		case "exact_url":
			u, err := url.Parse(strings.TrimSpace(rule.Pattern))
			if err != nil || u.Hostname() == "" || u.User != nil ||
				(u.Scheme != "http" && u.Scheme != "https" && u.Scheme != "ws" && u.Scheme != "wss") {
				return true
			}
			if db.CanonicalInterceptDomain(u.Hostname()) == host {
				return true
			}
		}
	}
	return false
}

func validPortOrEmpty(port string) bool { return port == "" || validPort(port) }
func validPort(port string) bool {
	n, err := strconv.Atoi(port)
	return err == nil && n > 0 && n <= 65535
}

func sameAuthority(a, b string) bool {
	ua, errA := url.Parse("http://" + a)
	ub, errB := url.Parse("http://" + b)
	return errA == nil && errB == nil && strings.EqualFold(ua.Hostname(), ub.Hostname()) && ua.Port() == ub.Port()
}

func removeHopHeaders(h http.Header) {
	for _, name := range strings.Split(h.Get("Connection"), ",") {
		h.Del(strings.TrimSpace(name))
	}
	for _, name := range []string{"Connection", "Keep-Alive", "Proxy-Authenticate", "Proxy-Authorization", "Proxy-Connection", "Te", "Trailer", "Transfer-Encoding", "Upgrade"} {
		h.Del(name)
	}
}
