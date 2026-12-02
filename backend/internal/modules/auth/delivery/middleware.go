package delivery

import (
	"mime"
	"net/http"

	"github.com/ARamosA0/WP_CRM/backend/internal/modules/auth/application"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/httpserver"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/apperr"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/authctx"
)

// RequireSession lets a request through only with a valid session cookie,
// and puts its authctx.Principal in the request context. Without one it
// answers 401 auth.required; if the session cannot be checked, 500.
func RequireSession(s *application.Service) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c, err := r.Cookie(CookieName)
			if err != nil || c.Value == "" {
				httpserver.WriteError(w, nil, apperr.Unauthorized("auth.required", "Inicia sesión para continuar."))
				return
			}
			p, err := s.Authenticate(r.Context(), c.Value)
			if err != nil {
				httpserver.WriteError(w, nil, err)
				return
			}
			next.ServeHTTP(w, r.WithContext(authctx.With(r.Context(), p)))
		})
	}
}

// RequireSameOrigin protects the session cookie from cross-site requests:
// a POST, PUT, PATCH or DELETE must carry exactly Origin: publicOrigin
// (else 403 auth.bad_origin) and a JSON body, which a plain HTML form cannot
// send (else 415 request.unsupported_media_type). Reads pass untouched.
func RequireSameOrigin(publicOrigin string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.Method {
			case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
			default:
				next.ServeHTTP(w, r)
				return
			}
			origins := r.Header.Values("Origin")
			if len(origins) != 1 || origins[0] == "" || origins[0] != publicOrigin {
				httpserver.WriteError(w, nil, apperr.Forbidden("auth.bad_origin", "La petición no viene de la app."))
				return
			}
			if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
				// apperr has no Kind for 415, so the body is written here
				// with the same shape WriteError uses.
				httpserver.WriteJSON(w, http.StatusUnsupportedMediaType, errorBody{Error: errorDetail{
					Code:    "request.unsupported_media_type",
					Message: "Los datos deben enviarse como JSON.",
				}})
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

type errorBody struct {
	Error errorDetail `json:"error"`
}

type errorDetail struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}
