package httpserver_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"log"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ARamosA0/WP_CRM/backend/internal/platform/httpserver"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/apperr"
)

const genericInternalBody = `{"error":{"code":"internal","message":"Ocurrió un error inesperado. Intenta de nuevo."}}`

// The production logger is a JSONHandler, which calls Error() on the logged
// error, so this also covers logging a nil *apperr.Error.
func TestWriteError_TypedNilIs500(t *testing.T) {
	var ae *apperr.Error
	var logs bytes.Buffer
	rec := httptest.NewRecorder()
	httpserver.WriteError(rec, slog.New(slog.NewJSONHandler(&logs, nil)), error(ae))
	if got := strings.TrimSpace(rec.Body.String()); rec.Code != http.StatusInternalServerError || got != genericInternalBody {
		t.Fatalf("%d %s, want 500 %s", rec.Code, got, genericInternalBody)
	}
	if !strings.Contains(logs.String(), `"level":"ERROR"`) || !strings.Contains(logs.String(), "apperr: nil *Error") {
		t.Fatalf("el error no quedó registrado: %q", logs.String())
	}
}

// A destination that is not a non-nil pointer is a bug in the handler, not
// in the request: it must reach WriteError unchanged and become a logged 500.
func TestDecodeJSON_BadDestinationIsProgrammerError(t *testing.T) {
	type payload struct {
		Name string `json:"name"`
	}
	cases := map[string]any{
		"struct por valor": payload{},
		"puntero nil":      (*payload)(nil),
		"nil":              nil,
	}
	for name, dst := range cases {
		r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"a"}`))
		err := httpserver.DecodeJSON(r, dst)
		if _, ok := err.(*json.InvalidUnmarshalError); !ok {
			t.Errorf("%s: err = %T %v, want *json.InvalidUnmarshalError", name, err, err)
			continue
		}
		var logs bytes.Buffer
		rec := httptest.NewRecorder()
		httpserver.WriteError(rec, slog.New(slog.NewTextHandler(&logs, nil)), err)
		if rec.Code != http.StatusInternalServerError || !strings.Contains(logs.String(), "level=ERROR") {
			t.Errorf("%s: status %d, logs %q; want a logged 500", name, rec.Code, logs.String())
		}
	}
}

// Not parallel: it swaps the process-wide default logger.
func TestWriteError_NilLoggerUsesDefault(t *testing.T) {
	prev, prevOut, prevFlags := slog.Default(), log.Writer(), log.Flags()
	t.Cleanup(func() {
		// Restoring the default slog logger does not restore the output of
		// the log package, so put that back too.
		slog.SetDefault(prev)
		log.SetOutput(prevOut)
		log.SetFlags(prevFlags)
	})
	var logs bytes.Buffer
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))

	rec := httptest.NewRecorder()
	httpserver.WriteError(rec, nil, errors.New("pgx: conexión rota"))
	if got := strings.TrimSpace(rec.Body.String()); rec.Code != http.StatusInternalServerError || got != genericInternalBody {
		t.Fatalf("%d %s, want 500 %s", rec.Code, got, genericInternalBody)
	}
	if !strings.Contains(logs.String(), "level=ERROR") || !strings.Contains(logs.String(), "pgx: conexión rota") {
		t.Fatalf("el logger por defecto no registró el error: %q", logs.String())
	}
}
