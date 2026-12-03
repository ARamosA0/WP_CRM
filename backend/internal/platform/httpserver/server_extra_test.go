package httpserver_test

import (
	"log/slog"
	"math"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/ARamosA0/WP_CRM/backend/internal/platform/httpserver"
)

func TestWriteJSON_UnencodableValueIs500(t *testing.T) {
	rec := httptest.NewRecorder()
	httpserver.WriteJSON(rec, http.StatusOK, math.NaN())
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("content-type = %q", ct)
	}
	want := `{"error":{"code":"internal","message":"Ocurrió un error inesperado. Intenta de nuevo."}}`
	if got := strings.TrimSpace(rec.Body.String()); got != want {
		t.Fatalf("body = %s, want %s", got, want)
	}
}

func TestRoutes_ReturnsCopy(t *testing.T) {
	srv := httpserver.New(slog.New(slog.DiscardHandler))
	got := srv.Routes()
	got[0] = "GET /mutated"
	if routes := srv.Routes(); !slices.Equal(routes, []string{"GET /healthz"}) {
		t.Fatalf("routes = %v after mutating the returned slice", routes)
	}
}
