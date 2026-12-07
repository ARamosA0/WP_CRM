package main

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ARamosA0/WP_CRM/backend/internal/platform/config"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/httpserver"
	"github.com/ARamosA0/WP_CRM/backend/tests/testkit"
)

// testVerifyToken is the webhook verify token configured in the App
// Dashboard of Meta, as the tests set it.
const testVerifyToken = "token-de-verificacion-de-prueba" //nolint:gosec // G101: fake token of the tests.

// testAppSecret is the app secret of Meta, as the tests set it.
const testAppSecret = "secreto-de-la-app-de-prueba" //nolint:gosec // G101: fake secret of the tests.

func newTestServer(t *testing.T) *httpserver.Server {
	t.Helper()
	srv, _ := newTestServerWithDB(t)
	return srv
}

// newTestServerWithDB builds the receptor as main does, over a fresh
// testkit database reached as the application role.
func newTestServerWithDB(t *testing.T) (*httpserver.Server, *testkit.DB) {
	t.Helper()
	db := testkit.NewPostgres(t)
	srv := newServer(slog.New(slog.DiscardHandler), config.Config{
		MetaWebhookVerifyToken: testVerifyToken,
		MetaAppSecret:          testAppSecret,
	}, db.App)
	if srv == nil {
		t.Fatal("newServer devolvió nil")
	}
	return srv, db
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

// The receptor exposes only its health check and the webhooks of Meta: a
// route added by accident would be reachable from the internet.
func TestReceptor_RoutesAreOnlyHealthzAndMetaWebhooks(t *testing.T) {
	srv := newTestServer(t)
	got := srv.Routes()
	want := []string{"GET /healthz", "GET /webhooks/meta", "POST /webhooks/meta"}
	if !slices.Equal(got, want) {
		t.Fatalf("routes = %v, want %v", got, want)
	}
}

// Meta verifies the webhook URL with a GET carrying hub.mode=subscribe, the
// verify token set in its App Dashboard and a challenge; the endpoint must
// answer the challenge (developers.facebook.com/docs/graph-api/webhooks/getting-started).
func TestMetaWebhookVerification_AnswersChallengeWhenTokenMatches(t *testing.T) {
	srv := newTestServer(t)
	rec := httptest.NewRecorder()
	target := "/webhooks/meta?hub.mode=subscribe&hub.verify_token=" + testVerifyToken + "&hub.challenge=1158201444"
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body %q", rec.Code, rec.Body.String())
	}
	if got := rec.Body.String(); got != "1158201444" {
		t.Fatalf("body = %q, want the challenge %q", got, "1158201444")
	}
}

// Anyone can call the verification URL; only the one who knows the verify
// token may subscribe it.
func TestMetaWebhookVerification_RejectsWrongToken(t *testing.T) {
	srv := newTestServer(t)
	rec := httptest.NewRecorder()
	target := "/webhooks/meta?hub.mode=subscribe&hub.verify_token=otro-token&hub.challenge=1158201444"
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403; body %q", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "1158201444") {
		t.Fatalf("body %q echoes the challenge to a caller with the wrong token", rec.Body.String())
	}
}

// signWith returns the X-Hub-Signature-256 value Meta would send for body
// if its app secret were secret: "sha256=" and the hex HMAC-SHA256 of the
// raw body (developers.facebook.com/docs/graph-api/webhooks/getting-started).
func signWith(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

// Only Meta knows the app secret, so a notification without a valid
// signature did not come from Meta.
func TestMetaWebhook_RejectsUnsignedOrBadlySigned(t *testing.T) {
	body := []byte(`{"object":"whatsapp_business_account","entry":[]}`)
	cases := []struct{ name, signature string }{
		{"sin firma", ""},
		{"firmado con otro secreto", signWith("otro-secreto", body)},
		{"firma con otro algoritmo", "sha1=" + strings.Repeat("ab", 20)},
		{"firma que no es hex", "sha256=zz"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := newTestServer(t)
			req := httptest.NewRequest(http.MethodPost, "/webhooks/meta", bytes.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			if tc.signature != "" {
				req.Header.Set("X-Hub-Signature-256", tc.signature)
			}
			rec := httptest.NewRecorder()
			srv.Handler().ServeHTTP(rec, req)
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want 401; body %q", rec.Code, rec.Body.String())
			}
		})
	}
}

// Meta expects 200 for every notification it signed; anything else makes it
// retry for up to 7 days.
func TestMetaWebhook_AcceptsValidSignature(t *testing.T) {
	body := []byte(`{"object":"whatsapp_business_account","entry":[]}`)
	srv := newTestServer(t)
	req := httptest.NewRequest(http.MethodPost, "/webhooks/meta", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Hub-Signature-256", signWith(testAppSecret, body))
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body %q", rec.Code, rec.Body.String())
	}
}

// postWebhook sends body to POST /webhooks/meta with the given
// X-Hub-Signature-256 and returns the response.
func postWebhook(srv *httpserver.Server, body []byte, signature string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/webhooks/meta", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Hub-Signature-256", signature)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	return rec
}

// The receptor keeps every notification Meta signed, exactly as it came, so
// nothing is lost if the processing fails later; what Meta did not sign is
// never stored.
func TestMetaWebhook_StoresSignedBodyAndNotBadlySigned(t *testing.T) {
	srv, db := newTestServerWithDB(t)
	signed := []byte(`{"object":"whatsapp_business_account","entry":[{"id":"firmado"}]}`)
	forged := []byte(`{"object":"whatsapp_business_account","entry":[{"id":"falsificado"}]}`)

	if rec := postWebhook(srv, signed, signWith(testAppSecret, signed)); rec.Code != http.StatusOK {
		t.Fatalf("firmado: status = %d, want 200; body %q", rec.Code, rec.Body.String())
	}
	if rec := postWebhook(srv, forged, signWith("otro-secreto", forged)); rec.Code != http.StatusUnauthorized {
		t.Fatalf("falsificado: status = %d, want 401; body %q", rec.Code, rec.Body.String())
	}

	rows, err := db.Owner.Query(t.Context(), `SELECT body FROM channels_meta_webhooks ORDER BY id`)
	if err != nil {
		t.Fatalf("leer los webhooks guardados: %v", err)
	}
	stored, err := pgx.CollectRows(rows, pgx.RowTo[[]byte])
	if err != nil {
		t.Fatalf("leer los webhooks guardados: %v", err)
	}
	if len(stored) != 1 || !bytes.Equal(stored[0], signed) {
		t.Fatalf("guardados = %q, want only the signed body %q", stored, signed)
	}
}
