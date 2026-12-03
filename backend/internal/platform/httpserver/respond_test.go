package httpserver_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ARamosA0/WP_CRM/backend/internal/platform/httpserver"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/apperr"
)

func TestWriteError_MapsKindsToStatusAndBody(t *testing.T) {
	cases := []struct {
		err       error
		status    int
		code, msg string
	}{
		{apperr.Invalid("x.invalid", "Dato inválido"), 400, "x.invalid", "Dato inválido"},
		{apperr.Unauthorized("auth.required", "Inicia sesión"), 401, "auth.required", "Inicia sesión"},
		{apperr.Forbidden("x.forbidden", "Sin permiso"), 403, "x.forbidden", "Sin permiso"},
		{apperr.NotFound("x.not_found", "No existe"), 404, "x.not_found", "No existe"},
		{apperr.Conflict("x.conflict", "Ya existe"), 409, "x.conflict", "Ya existe"},
		{apperr.RateLimited("x.slow", "Espera"), 429, "x.slow", "Espera"},
		{errors.New("pgx: conexión rota"), 500, "internal", "Ocurrió un error inesperado. Intenta de nuevo."},
	}
	for _, c := range cases {
		rec := httptest.NewRecorder()
		httpserver.WriteError(rec, slog.New(slog.DiscardHandler), c.err)
		var body struct {
			Error struct{ Code, Message string }
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		if rec.Code != c.status || body.Error.Code != c.code || body.Error.Message != c.msg {
			t.Errorf("%v → %d %+v", c.err, rec.Code, body)
		}
	}
}

func TestDecodeJSON_RejectsUnknownFieldsAndHugeBodies(t *testing.T) {
	var dst struct {
		Name string `json:"name"`
	}
	r := httptest.NewRequest("POST", "/", strings.NewReader(`{"name":"a","extra":1}`))
	if apperr.KindOf(httpserver.DecodeJSON(r, &dst)) != apperr.KindInvalid {
		t.Fatal("campo desconocido aceptado")
	}
	big := `{"name":"` + strings.Repeat("a", 1<<20) + `"}`
	r = httptest.NewRequest("POST", "/", strings.NewReader(big))
	err := httpserver.DecodeJSON(r, &dst)
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Code != "request.too_large" {
		t.Fatalf("err = %v", err)
	}
}

func TestWriteError_WrappedAppErrorKeepsItsStatus(t *testing.T) {
	rec := httptest.NewRecorder()
	err := fmt.Errorf("servicio: %w", apperr.Conflict("x.conflict", "Ya existe"))
	httpserver.WriteError(rec, slog.New(slog.DiscardHandler), err)
	want := `{"error":{"code":"x.conflict","message":"Ya existe"}}`
	if got := strings.TrimSpace(rec.Body.String()); rec.Code != http.StatusConflict || got != want {
		t.Fatalf("%d %s, want 409 %s", rec.Code, got, want)
	}
}

func TestWriteError_RespondsWithJSONContentType(t *testing.T) {
	for _, err := range []error{apperr.NotFound("x.not_found", "No existe"), errors.New("boom")} {
		rec := httptest.NewRecorder()
		httpserver.WriteError(rec, slog.New(slog.DiscardHandler), err)
		if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
			t.Errorf("%v: content-type = %q", err, ct)
		}
	}
}

func TestWriteError_InternalErrorsAreLoggedButNeverExposed(t *testing.T) {
	cases := map[string]error{
		"error común": errors.New("pgx: clave=secreta"),
		"apperr interno": &apperr.Error{
			Kind: apperr.KindInternal, Code: "db.secret", Message: "detalle secreto",
			Err: errors.New("pgx: clave=secreta"),
		},
		"apperr sin Kind":  &apperr.Error{Code: "db.secret", Message: "detalle secreto"},
		"Kind desconocido": &apperr.Error{Kind: apperr.Kind(99), Code: "db.secret", Message: "detalle secreto"},
		"interno envuelto": fmt.Errorf("repo: %w", errors.New("pgx: clave=secreta")),
	}
	want := `{"error":{"code":"internal","message":"Ocurrió un error inesperado. Intenta de nuevo."}}`
	for name, err := range cases {
		var logs bytes.Buffer
		rec := httptest.NewRecorder()
		httpserver.WriteError(rec, slog.New(slog.NewTextHandler(&logs, nil)), err)
		if got := strings.TrimSpace(rec.Body.String()); rec.Code != http.StatusInternalServerError || got != want {
			t.Errorf("%s: %d %s, want 500 %s", name, rec.Code, got, want)
		}
		if !strings.Contains(logs.String(), "level=ERROR") || !strings.Contains(logs.String(), err.Error()) {
			t.Errorf("%s: el error real no quedó registrado: %q", name, logs.String())
		}
	}
}

func TestDecodeJSON_AcceptsValidBody(t *testing.T) {
	var dst struct {
		Name string `json:"name"`
	}
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("{\"name\":\"Ana\"}\n"))
	if err := httpserver.DecodeJSON(r, &dst); err != nil || dst.Name != "Ana" {
		t.Fatalf("err = %v, name = %q", err, dst.Name)
	}
}

func TestDecodeJSON_AcceptsBodyOfExactly1MiB(t *testing.T) {
	var dst struct {
		Name string `json:"name"`
	}
	prefix, suffix := `{"name":"`, `"}`
	body := prefix + strings.Repeat("a", 1<<20-len(prefix)-len(suffix)) + suffix
	if len(body) != 1<<20 {
		t.Fatalf("len(body) = %d, want 1 MiB", len(body))
	}
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	if err := httpserver.DecodeJSON(r, &dst); err != nil {
		t.Fatalf("err = %v", err)
	}
}

func TestDecodeJSON_RejectsInvalidBodies(t *testing.T) {
	cases := map[string]string{
		"vacío":           "",
		"solo espacios":   " \n\t",
		"incompleto":      `{"name":`,
		"no es JSON":      "hola",
		"tipo incorrecto": `{"name":5}`,
		"dos valores":     `{"name":"a"}{"name":"b"}`,
		"basura al final": `{"name":"a"} x`,
		"llave de más":    `{"name":"a"}}`,
	}
	for name, body := range cases {
		var dst struct {
			Name string `json:"name"`
		}
		r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
		err := httpserver.DecodeJSON(r, &dst)
		var ae *apperr.Error
		if !errors.As(err, &ae) || ae.Kind != apperr.KindInvalid || ae.Code != "request.invalid_json" || ae.Message == "" {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}
