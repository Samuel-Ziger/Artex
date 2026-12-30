package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestBridgeForwardsOnlyCallback(t *testing.T) {
	token := strings.Repeat("A", 32)
	called := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called++
		if r.URL.Path != "/oast/"+token || r.URL.RawQuery != "" || r.Method != http.MethodPost {
			t.Errorf("requisição encaminhada inesperada: %s %s", r.Method, r.URL)
		}
		if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" || r.Header.Get("X-Forwarded-Host") != "" {
			t.Error("cabeçalhos privados chegaram ao backend")
		}
		if r.UserAgent() != "teste-oast" {
			t.Errorf("User-Agent inesperado: %q", r.UserAgent())
		}
		body, _ := io.ReadAll(r.Body)
		if string(body) != "marcador" {
			t.Errorf("corpo inesperado: %q", body)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer upstream.Close()

	bridge := newOASTBridgeHandler(upstream.URL)
	request := httptest.NewRequest(http.MethodPost, "/oast/"+token+"?origem=teste", strings.NewReader("marcador"))
	request.Header.Set("Authorization", "Bearer privado")
	request.Header.Set("Cookie", "sessao=privada")
	request.Header.Set("X-Forwarded-Host", "painel.example")
	request.Header.Set("User-Agent", "teste-oast")
	response := httptest.NewRecorder()
	bridge.ServeHTTP(response, request)
	if response.Code != http.StatusNoContent || called != 1 || response.Body.Len() != 0 {
		t.Fatalf("callback: status=%d chamadas=%d corpo=%q", response.Code, called, response.Body.String())
	}

	for _, path := range []string{"/", "/api/tasks", "/oast/curto", "/oast/" + token + "/api", "/oast/%2f" + token} {
		request := httptest.NewRequest(http.MethodGet, path, nil)
		response := httptest.NewRecorder()
		bridge.ServeHTTP(response, request)
		if response.Code != http.StatusNotFound || called != 1 {
			t.Errorf("rota %q: status=%d chamadas=%d", path, response.Code, called)
		}
	}
}

func TestBridgeRejectsMethodsAndLargeBodies(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Error("requisição bloqueada chegou ao backend")
		w.WriteHeader(http.StatusNoContent)
	}))
	defer upstream.Close()
	bridge := newOASTBridgeHandler(upstream.URL)
	path := "/oast/" + strings.Repeat("A", 32)

	for _, test := range []struct {
		method string
		body   string
		status int
	}{
		{http.MethodPut, "", http.StatusMethodNotAllowed},
		{http.MethodPost, strings.Repeat("a", 4097), http.StatusRequestEntityTooLarge},
	} {
		response := httptest.NewRecorder()
		bridge.ServeHTTP(response, httptest.NewRequest(test.method, path, strings.NewReader(test.body)))
		if response.Code != test.status {
			t.Errorf("%s com %d bytes: status=%d, esperado=%d", test.method, len(test.body), response.Code, test.status)
		}
	}
}
