package httpserver

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/ARamosA0/WP_CRM/backend/internal/shared/apperr"
)

// maxBodyBytes is the largest request body DecodeJSON accepts (1 MiB).
const maxBodyBytes = 1 << 20

// statusByKind maps each client-facing Kind to its HTTP status. KindInternal
// and unknown kinds are left out on purpose: they become a generic 500.
var statusByKind = map[apperr.Kind]int{
	apperr.KindInvalid:      http.StatusBadRequest,
	apperr.KindUnauthorized: http.StatusUnauthorized,
	apperr.KindForbidden:    http.StatusForbidden,
	apperr.KindNotFound:     http.StatusNotFound,
	apperr.KindConflict:     http.StatusConflict,
	apperr.KindRateLimited:  http.StatusTooManyRequests,
}

type errorBody struct {
	Error errorDetail `json:"error"`
}

type errorDetail struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// WriteError writes err as {"error":{"code":...,"message":...}}. When err's
// chain holds an *apperr.Error with a client-facing Kind, the status comes
// from that Kind and the body carries its Code and Message. Any other error,
// including an internal or unknown Kind, is logged with logger.Error and
// answered with a generic 500 that never reveals its text; so is a nil
// *apperr.Error (a typed nil returned as error). A nil logger falls back to
// slog.Default().
func WriteError(w http.ResponseWriter, logger *slog.Logger, err error) {
	if ae, ok := errors.AsType[*apperr.Error](err); ok && ae != nil {
		if status, ok := statusByKind[ae.Kind]; ok {
			WriteJSON(w, status, errorBody{Error: errorDetail{Code: ae.Code, Message: ae.Message}})
			return
		}
	}
	if logger == nil {
		logger = slog.Default()
	}
	logger.Error("error interno", "error", err)
	writeInternalError(w)
}

// DecodeJSON decodes the request body into dst. The body must be at most
// 1 MiB and hold a single JSON value, optionally followed by whitespace, with
// no fields that dst does not declare. Otherwise it returns an apperr
// KindInvalid error with code request.too_large or request.invalid_json.
// When dst is not a non-nil pointer, the bug is in the caller, not the
// request: the *json.InvalidUnmarshalError is returned unchanged (once a
// well-formed body has been read), and WriteError answers it with a logged
// 500.
//
// encoding/json matches keys case-insensitively and lets the last duplicate
// win, so {"role":"user","ROLE":"admin"} sets Role to "admin". Never bind
// security-sensitive fields such as role, organization_id or user_id from
// client JSON: take them from the session or the server.
func DecodeJSON(r *http.Request, dst any) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, maxBodyBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		if _, ok := errors.AsType[*json.InvalidUnmarshalError](err); ok {
			return err
		}
		return decodeError(err)
	}
	// Anything but whitespace after the value makes the body invalid.
	if err := dec.Decode(&json.RawMessage{}); !errors.Is(err, io.EOF) {
		return decodeError(err)
	}
	return nil
}

// decodeError turns a failed (or unexpectedly successful) read of the body
// into the matching client error.
func decodeError(err error) error {
	if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
		return apperr.Invalid("request.too_large", "Los datos enviados superan el tamaño permitido.")
	}
	return apperr.Invalid("request.invalid_json", "Los datos enviados no tienen un formato válido.")
}
