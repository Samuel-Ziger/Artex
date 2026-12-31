package scopenet

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/BaaRai/NeuroArtex/db"
)

func TestRequiredHeadersBlockOpaqueConnect(t *testing.T) {
	h := &scopedHandler{requiredHeaders: []db.TaskRequiredHeader{{Name: "X-Correlation-Id", Value: "bc-ziger"}}}
	r := httptest.NewRequest(http.MethodConnect, "https://example.test:443", nil)
	r.Host = "example.test:443"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusForbidden || w.Header().Get("X-Artex-Header-Denied") != "1" {
		t.Fatalf("CONNECT deveria ser recusado: status=%d headers=%v", w.Code, w.Header())
	}
}

func TestTaskHTTPClientNeedsPolicySource(t *testing.T) {
	if client, cleanup, err := NewHTTPClient(nil, 12, time.Second); err == nil || client != nil || cleanup != nil {
		t.Fatalf("cliente sem banco deveria falhar fechado: client=%v cleanup_presente=%t err=%v", client, cleanup != nil, err)
	}
}

func TestRequiredHeaderTransportHTTPSRedirectAndDeniedHop(t *testing.T) {
	var firstHits, secondHits atomic.Int32
	second := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		secondHits.Add(1)
		if got := r.Header.Get("X-Correlation-Id"); got != "bc-ziger" {
			t.Errorf("cabeçalho do segundo salto = %q", got)
		}
		_, _ = io.WriteString(w, "ok")
	}))
	defer second.Close()
	secondURL, err := url.Parse(second.URL)
	if err != nil {
		t.Fatal(err)
	}
	secondURL.Host = net.JoinHostPort("two.example.com", secondURL.Port())
	first := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		firstHits.Add(1)
		if got := r.Header.Get("X-Correlation-Id"); got != "bc-ziger" {
			t.Errorf("cabeçalho do primeiro salto = %q", got)
		}
		http.Redirect(w, r, secondURL.String()+"/seen", http.StatusFound)
	}))
	defer first.Close()
	firstURL, err := url.Parse(first.URL)
	if err != nil {
		t.Fatal(err)
	}
	firstURL.Host = net.JoinHostPort("one.example.com", firstURL.Port())
	makeClient := func(allowSecond bool) *http.Client {
		tr := &requiredHeaderTransport{
			headers: []db.TaskRequiredHeader{{Name: "X-Correlation-Id", Value: "bc-ziger"}},
			// Both local TLS fixtures use the httptest certificate. Real calls use
			// system roots because NewHTTPClient leaves tlsConfig nil.
			tlsConfig: first.Client().Transport.(*http.Transport).TLSClientConfig,
			authorize: func(_ context.Context, u *url.URL, _ bool) (net.IP, error) {
				if u.Hostname() == "one.example.com" || allowSecond && u.Hostname() == "two.example.com" {
					return net.ParseIP("127.0.0.1"), nil
				}
				return nil, errors.New("fora do escopo")
			},
		}
		return &http.Client{Transport: tr, Timeout: time.Second}
	}
	request, err := http.NewRequest(http.MethodGet, firstURL.String()+"/start", nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("X-Correlation-Id", "valor incorreto")
	resp, err := makeClient(true).Do(request)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || firstHits.Load() != 1 || secondHits.Load() != 1 {
		t.Fatalf("redirecionamento autorizado: status=%d hits=%d/%d", resp.StatusCode, firstHits.Load(), secondHits.Load())
	}
	_, err = makeClient(false).Get(firstURL.String() + "/start")
	if err == nil || !strings.Contains(err.Error(), "fora do escopo") || firstHits.Load() != 2 || secondHits.Load() != 1 {
		t.Fatalf("redirecionamento proibido: err=%v hits=%d/%d", err, firstHits.Load(), secondHits.Load())
	}
}
