package httpserver_test

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/ARamosA0/WP_CRM/backend/internal/platform/httpserver"
)

func TestHealthz_ReturnsOK(t *testing.T) {
	srv := httpserver.New(slog.New(slog.DiscardHandler))
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("content-type = %q", ct)
	}
	if got := strings.TrimSpace(rec.Body.String()); got != `{"status":"ok"}` {
		t.Fatalf("body = %s", got)
	}
}

func TestRoutes_ListsRegisteredPatterns(t *testing.T) {
	srv := httpserver.New(slog.New(slog.DiscardHandler))
	srv.Handle("GET /api/x", http.NotFoundHandler())
	got := srv.Routes()
	want := []string{"GET /healthz", "GET /api/x"}
	if !slices.Equal(got, want) {
		t.Fatalf("routes = %v, want %v", got, want)
	}
}
