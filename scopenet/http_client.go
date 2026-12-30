package scopenet

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"time"

	"github.com/BaaRai/NeuroArtex/db"
)

// NewHTTPClient returns a fail-closed client for task target requests. Every
// redirect is sent through the same scoped proxy. The caller must call cleanup.
func NewHTTPClient(database *db.DB, taskID int64, timeout time.Duration) (*http.Client, func(), error) {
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
