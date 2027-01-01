//go:build webui

package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWebAPIRejectsBareStateGet(t *testing.T) {
	c := &webController{apiToken: "secret-token"}
	mux := http.NewServeMux()
	c.routes(mux, []byte("token=__SUNRAY_TOKEN__"))

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/state", nil))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("bare GET /api/state status = %d, want 403", rec.Code)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/state", nil)
	req.Header.Set("X-SunRay-Token", "secret-token")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("token GET /api/state status = %d, body %s", rec.Code, rec.Body.String())
	}
}

func TestWebAPIRejectsCrossOriginPost(t *testing.T) {
	c := &webController{apiToken: "secret-token"}
	mux := http.NewServeMux()
	c.routes(mux, []byte("ok"))

	req := httptest.NewRequest(http.MethodPost, "/api/stop", strings.NewReader("{}"))
	req.Host = "127.0.0.1:3785"
	req.Header.Set("X-SunRay-Token", "secret-token")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://evil.example")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("cross-origin POST status = %d, want 403", rec.Code)
	}
}

func TestWebPageEmbedsAPIToken(t *testing.T) {
	c := &webController{apiToken: "secret-token"}
	mux := http.NewServeMux()
	c.routes(mux, []byte("const SUNRAY_TOKEN = \"__SUNRAY_TOKEN__\";"))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if !strings.Contains(rec.Body.String(), "secret-token") {
		t.Fatalf("page did not receive the API token: %s", rec.Body.String())
	}
}
