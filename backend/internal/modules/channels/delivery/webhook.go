// Package delivery is the entry point of the channels module. The receptor
// process serves its Meta webhook routes.
package delivery

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/ARamosA0/WP_CRM/backend/internal/modules/channels/application"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/httpserver"
)

// MaxWebhookBytes is the largest notification body accepted: Meta sends
// up to 3 MB.
const MaxWebhookBytes = 3 << 20

// RegisterWebhooks registers the Meta webhook routes on the receptor's
// server; s keeps the notifications. verifyToken is the token set in the
// App Dashboard of Meta and appSecret the secret of the Meta app, which
// signs every notification.
func RegisterWebhooks(srv *httpserver.Server, logger *slog.Logger, s *application.Service, verifyToken, appSecret string) {
	srv.Handle("GET /webhooks/meta", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if subtle.ConstantTimeCompare([]byte(q.Get("hub.verify_token")), []byte(verifyToken)) != 1 {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		// The challenge goes back as plain text that browsers must not sniff
		// as HTML, and only to whoever knows the verify token.
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		_, _ = io.WriteString(w, q.Get("hub.challenge")) //nolint:gosec // G705: plain text with nosniff, see above.
	}))
	srv.Handle("POST /webhooks/meta", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, MaxWebhookBytes))
		if _, tooBig := errors.AsType[*http.MaxBytesError](err); tooBig {
			w.WriteHeader(http.StatusRequestEntityTooLarge)
			return
		}
		if err != nil || !validSignature(r.Header.Get("X-Hub-Signature-256"), body, appSecret) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		// On failure Meta gets a 500 and sends the notification again.
		if err := s.ReceiveMetaWebhook(r.Context(), body); err != nil {
			httpserver.WriteError(w, logger, err)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
}

// validSignature reports whether header is "sha256=" followed by the hex
// HMAC-SHA256 of body keyed with appSecret.
func validSignature(header string, body []byte, appSecret string) bool {
	hexSum, ok := strings.CutPrefix(header, "sha256=")
	if !ok {
		return false
	}
	got, err := hex.DecodeString(hexSum)
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, []byte(appSecret))
	mac.Write(body)
	return hmac.Equal(got, mac.Sum(nil))
}
