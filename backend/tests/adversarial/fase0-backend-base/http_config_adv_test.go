package adversarial_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ARamosA0/WP_CRM/backend/internal/platform/config"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/httpserver"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/apperr"
)

func decodeCode(t *testing.T, body string) string {
	t.Helper()
	var dst struct {
		Name string `json:"name"`
	}
	err := httpserver.DecodeJSON(httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body)), &dst)
	if err == nil {
		return ""
	}
	var ae *apperr.Error
	if !errors.As(err, &ae) {
		t.Fatalf("error no es apperr: %v", err)
	}
	return ae.Code
}

// Límite de tamaño: el corte de 1 MiB cae en medio de un emoji de 4 bytes;
// 1 MiB + 1 byte debe ser too_large.
func TestAdv_DecodeJSON_SizeBoundaryWithEmoji(t *testing.T) {
	t.Parallel()
	const limit = 1 << 20
	prefix, suffix := `{"name":"`, `"}`
	fill := limit - len(prefix) - len(suffix)
	emojis := strings.Repeat("😀", fill/4)
	exact := prefix + emojis + strings.Repeat("a", fill-len(emojis)) + suffix
	if len(exact) != limit {
		t.Fatalf("armado: %d", len(exact))
	}
	if c := decodeCode(t, exact); c != "" {
		t.Fatalf("exactamente 1 MiB con emojis: %s", c)
	}
	if c := decodeCode(t, exact+" "); c != "request.too_large" {
		t.Fatalf("1 MiB + 1 byte: %q, want request.too_large", c)
	}
	if c := decodeCode(t, prefix+strings.Repeat("😀", limit/4+1)+suffix); c != "request.too_large" {
		t.Fatalf("emojis > 1 MiB: %q", c)
	}
}

// Entradas extremas: anidamiento profundo, basura tras el valor, cuerpo
// vacío, varios valores. Todas deben ser invalid_json, nunca pánico.
func TestAdv_DecodeJSON_HostileBodies(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		"anidado 500k":     strings.Repeat("[", 500_000),
		"vacío":            "",
		"dos objetos":      `{"name":"a"}{"name":"b"}`,
		"basura":           `{"name":"a"} x`,
		"campo extra":      `{"name":"a","Name2":1}`,
		"tipo erróneo":     `{"name":1}`,
		"BOM":              "\xef\xbb\xbf{\"name\":\"a\"}",
		"comentario":       `{"name":"a"} // x`,
		"objeto anidado ∞": strings.Repeat(`{"name":`, 100_000),
	}
	for name, body := range cases {
		if c := decodeCode(t, body); c != "request.invalid_json" {
			t.Errorf("%s: código %q, want request.invalid_json", name, c)
		}
	}
	// Observaciones (dudosas): lo que se acepta.
	for name, body := range map[string]string{
		"null":           `null`,
		"UTF-8 inválido": "{\"name\":\"\xff\xfe\"}",
		"NUL escapado":   `{"name":"a\u0000b"}`,
		"clave en MAYÚS": `{"NAME":"a"}`,
	} {
		if c := decodeCode(t, body); c == "" {
			t.Logf("DUDOSO: DecodeJSON acepta %s: %q", name, body)
		}
	}
}

// Errores: un Kind fuera de rango y un error interno con datos sensibles
// nunca se exponen; un mensaje con HTML/emoji sale escapado como JSON.
func TestAdv_WriteError_UnknownKindAndEscaping(t *testing.T) {
	t.Parallel()
	rec := httptest.NewRecorder()
	httpserver.WriteError(rec, slog.New(slog.DiscardHandler), fmt.Errorf("x: %w", &apperr.Error{Kind: apperr.Kind(99), Code: "secreto", Message: "password=hunter2"}))
	if rec.Code != 500 || strings.Contains(rec.Body.String(), "hunter2") || strings.Contains(rec.Body.String(), "secreto") {
		t.Fatalf("Kind(99): %d %s", rec.Code, rec.Body)
	}
	rec = httptest.NewRecorder()
	httpserver.WriteError(rec, slog.New(slog.DiscardHandler), apperr.Invalid("x.y", `<script>alert(1)</script> 😀`))
	var body struct {
		Error struct{ Code, Message string }
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || rec.Code != 400 {
		t.Fatalf("%d %v", rec.Code, err)
	}
	if strings.Contains(rec.Body.String(), "<script>") {
		t.Fatalf("HTML sin escapar en el JSON: %s", rec.Body)
	}
	if body.Error.Message != `<script>alert(1)</script> 😀` {
		t.Fatalf("mensaje alterado: %q", body.Error.Message)
	}
}

// Servidor: /healthz solo con GET (y HEAD); otro método → 405; rutas
// desconocidas → 404.
func TestAdv_Healthz_Methods(t *testing.T) {
	t.Parallel()
	srv := httpserver.New(slog.New(slog.DiscardHandler))
	for method, want := range map[string]int{
		http.MethodGet: 200, http.MethodHead: 200, http.MethodPost: 405, http.MethodDelete: 405,
	} {
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, httptest.NewRequest(method, "/healthz", nil))
		if rec.Code != want {
			t.Errorf("%s /healthz = %d, want %d", method, rec.Code, want)
		}
	}
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz/../../etc/passwd", nil))
	if rec.Code == 200 && strings.Contains(rec.Body.String(), "root") {
		t.Fatal("recorrido de ruta")
	}
}

func load(vals map[string]string) error {
	base := map[string]string{"DATABASE_URL": "postgres://app", "PUBLIC_ORIGIN": "http://localhost:5173"}
	for k, v := range vals {
		base[k] = v
	}
	_, err := config.Load(func(k string) string { return base[k] })
	return err
}

// Orígenes: valores que el navegador nunca enviaría como Origin deben
// rechazarse (el chequeo CSRF compara cadenas exactas).
func TestAdv_Config_PublicOriginHostile(t *testing.T) {
	t.Parallel()
	mustReject := []string{
		"http://localhost:5173/",
		"HTTP://localhost:5173",
		"http://LOCALHOST:5173",
		"http://user:pw@localhost:5173",
		"http://localhost:5173?x=1",
		"http://localhost:5173#f",
		"javascript://localhost",
		"null",
		"http://localhost:5173 ",
		" http://localhost:5173",
		"https://example.com:443",
		"http://",
	}
	for _, o := range mustReject {
		if load(map[string]string{"PUBLIC_ORIGIN": o}) == nil {
			t.Errorf("PUBLIC_ORIGIN %q aceptado", o)
		}
	}
	// Observaciones dudosas: el navegador envía el host en punycode y el
	// puerto en rango; estos valores nunca coincidirán con Origin.
	for _, o := range []string{"http://café.pe", "http://localhost:99999", "https://*.example.com", "http://localhost:0"} {
		if load(map[string]string{"PUBLIC_ORIGIN": o}) == nil {
			t.Logf("DUDOSO: PUBLIC_ORIGIN %q aceptado; ningún navegador lo enviaría así", o)
		}
	}
}

// Zonas horarias y duraciones extremas en la configuración.
func TestAdv_Config_TimezoneAndTTL(t *testing.T) {
	t.Parallel()
	for _, tz := range []string{"Mars/Olympus", "../../etc/passwd", "America/Lima\x00", "+05:00"} {
		if load(map[string]string{"DEFAULT_TIMEZONE": tz}) == nil {
			t.Errorf("DEFAULT_TIMEZONE %q aceptado", tz)
		}
	}
	for _, ttl := range []string{"-1h", "0", "0s", "9999999999h", "1 hora", "720H"} {
		if load(map[string]string{"SESSION_TTL": ttl}) == nil {
			t.Errorf("SESSION_TTL %q aceptado", ttl)
		}
	}
	for _, tz := range []string{"Local"} {
		if load(map[string]string{"DEFAULT_TIMEZONE": tz}) == nil {
			t.Logf("DUDOSO: DEFAULT_TIMEZONE %q aceptado (Local depende del servidor)", tz)
		}
	}
	if load(map[string]string{"SESSION_TTL": "1ns"}) == nil {
		t.Logf("DUDOSO: SESSION_TTL=1ns aceptado (sesiones que vencen al instante)")
	}
	for _, v := range []string{"yes", "TRUE ", "sí"} {
		if load(map[string]string{"COOKIE_SECURE": v}) == nil {
			t.Errorf("COOKIE_SECURE %q aceptado", v)
		}
	}
}
