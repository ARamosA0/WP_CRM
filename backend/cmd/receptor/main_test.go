package main

import (
	"encoding/json"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/ARamosA0/WP_CRM/backend/internal/platform/httpserver"
)

func newTestServer(t *testing.T) *httpserver.Server {
	t.Helper()
	srv := newServer(slog.New(slog.DiscardHandler))
	if srv == nil {
		t.Fatal("newServer devolvió nil")
	}
	return srv
}

func TestReceptorHealthz_ReturnsOK(t *testing.T) {
	srv := newTestServer(t)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("content-type = %q, want application/json", ct)
	}
	var got map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("body %q no es un objeto JSON: %v", rec.Body.String(), err)
	}
	if want := map[string]any{"status": "ok"}; !maps.Equal(got, want) {
		t.Fatalf("body = %v, want %v", got, want)
	}
}

// Until the webhooks are designed the receptor must expose nothing else:
// a route added by accident would be reachable from the internet.
func TestReceptor_HasOnlyHealthzForNow(t *testing.T) {
	srv := newTestServer(t)
	got := srv.Routes()
	want := []string{"GET /healthz"}
	if !slices.Equal(got, want) {
		t.Fatalf("routes = %v, want %v", got, want)
	}
}
