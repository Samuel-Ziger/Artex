package main

import (
	"bytes"
	"io"
	"log"
	"net/http"
	"regexp"
	"strings"
	"time"
)

const (
	bridgeAddress = "127.0.0.1:8790"
	backendURL    = "http://127.0.0.1:8787"
)

var callbackPath = regexp.MustCompile(`^/oast/[A-Za-z0-9_-]{32}$`)

func newOASTBridgeHandler(backend string) http.Handler {
	client := &http.Client{
		Timeout: 5 * time.Second,
		Transport: &http.Transport{
			Proxy: nil,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		// Rebuild the upstream URL from a fixed origin and a strictly checked path.
		// Never forward an inbound Host, query, cookie, authorization or proxy header.
		if r.URL.RawPath != "" || !callbackPath.MatchString(r.URL.Path) {
			http.NotFound(w, r)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		body, err := io.ReadAll(io.LimitReader(r.Body, 4097))
		if err != nil || len(body) > 4096 {
			w.WriteHeader(http.StatusRequestEntityTooLarge)
			return
		}
		request, err := http.NewRequestWithContext(r.Context(), r.Method, strings.TrimRight(backend, "/")+r.URL.Path, bytes.NewReader(body))
		if err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		request.Header.Set("User-Agent", r.UserAgent())
		response, err := client.Do(request)
		if err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		defer response.Body.Close()
		// The callback needs only a status. Never expose an upstream response body.
		switch response.StatusCode {
		case http.StatusNoContent, http.StatusNotFound, http.StatusServiceUnavailable:
			w.WriteHeader(response.StatusCode)
		default:
			w.WriteHeader(http.StatusBadGateway)
		}
	})
}

func main() {
	server := &http.Server{
		Addr:              bridgeAddress,
		Handler:           newOASTBridgeHandler(backendURL),
		ReadHeaderTimeout: 3 * time.Second,
		ReadTimeout:       6 * time.Second,
		WriteTimeout:      7 * time.Second,
		IdleTimeout:       15 * time.Second,
		MaxHeaderBytes:    8192,
	}
	log.Printf("ponte HTTP OAST escutando em %s", bridgeAddress)
	log.Fatal(server.ListenAndServe())
}
