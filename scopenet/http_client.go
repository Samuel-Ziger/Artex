package scopenet

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"net/url"
	"time"

	"github.com/BaaRai/NeuroArtex/db"
)

// NewHTTPClient returns a fail-closed client for task target requests. Every
// redirect is sent through the same scoped proxy. The caller must call cleanup.
func NewHTTPClient(database *db.DB, taskID int64, timeout time.Duration) (*http.Client, func(), error) {
	if database == nil || taskID <= 0 {
		return nil, nil, errors.New("cliente HTTP com escopo exige banco e tarefa")
	}
	headers, err := database.TaskRequiredHeaders(taskID)
	if err != nil {
		return nil, nil, err
	}
	if len(headers) > 0 {
		// Trusted in-process callers add the mandatory headers to the actual
		// TLS request. External tools never get this direct route: their scoped
		// proxy refuses opaque CONNECT tunnels instead.
		tr := &requiredHeaderTransport{scope: &scopedHandler{db: database, taskID: taskID}, headers: headers}
		return &http.Client{Timeout: timeout, Transport: tr}, func() {}, nil
	}
	proxy, err := New(database, taskID)
	if err != nil {
		return nil, nil, err
	}
	proxyURL := &url.URL{Scheme: "http", Host: "artex-scope-proxy"}
	transport := &http.Transport{
		Proxy: http.ProxyURL(proxyURL),
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{Timeout: 10 * time.Second}).DialContext(ctx, "unix", proxy.SocketPath)
		},
		TLSHandshakeTimeout: 10 * time.Second,
	}
	cleanup := func() {
		transport.CloseIdleConnections()
		_ = proxy.Close()
	}
	return &http.Client{Timeout: timeout, Transport: transport}, cleanup, nil
}

type requiredHeaderTransport struct {
	scope   *scopedHandler
	headers []db.TaskRequiredHeader
	// Test seams only; production uses the task scope and system TLS roots.
	authorize func(context.Context, *url.URL, bool) (net.IP, error)
	tlsConfig *tls.Config
}

func (t *requiredHeaderTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r == nil || r.URL == nil || !r.URL.IsAbs() || r.URL.User != nil ||
		(r.URL.Scheme != "http" && r.URL.Scheme != "https") || r.Method == http.MethodConnect {
		return nil, errors.New("requisição HTTP inválida para política de cabeçalhos")
	}
	if r.Host != "" && !sameAuthority(r.Host, r.URL.Host) {
		return nil, errors.New("Host divergente do alvo autorizado")
	}
	authorize := t.authorize
	if authorize == nil {
		authorize = t.scope.authorize
	}
	ip, err := authorize(r.Context(), r.URL, false)
	if err != nil {
		return nil, err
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
		Proxy:           nil,
		TLSClientConfig: t.tlsConfig,
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{Timeout: 10 * time.Second}).DialContext(ctx, network, addr)
		},
		DisableKeepAlives:     true,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 60 * time.Second,
	}
	copy := r.Clone(r.Context())
	copy.RequestURI = ""
	removeHopHeaders(copy.Header)
	for _, header := range t.headers {
		copy.Header.Set(header.Name, header.Value)
	}
	resp, err := transport.RoundTrip(copy)
	transport.CloseIdleConnections()
	return resp, err
}
