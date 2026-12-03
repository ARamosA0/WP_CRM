// Package delivery exposes auth over HTTP: the session endpoints and the
// middlewares that check the session cookie and the request's origin.
package delivery

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/ARamosA0/WP_CRM/backend/internal/modules/auth/application"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/httpserver"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/authctx"
)

// CookieName is the name of the session cookie.
const CookieName = "wacrm_session"

// CookieConfig sets the session cookie: Secure (COOKIE_SECURE) and how long
// it lasts (SESSION_TTL).
type CookieConfig struct {
	Secure bool
	TTL    time.Duration
}

// Register adds the auth routes to srv:
//
//	POST /api/auth/signup                    201 + cookie, profile
//	POST /api/auth/login                     200 + cookie, profile
//	POST /api/auth/logout                    204, clears the cookie (session required)
//	GET  /api/auth/me                        200, profile (session required)
//	POST /api/auth/password-reset/request    202 always
//	POST /api/auth/password-reset/confirm    204
//
// The profile is {"user":{"id","name","email"},"organization":{"id","name","business_type"}}.
// The caller wraps the routes in RequireSameOrigin.
func Register(srv *httpserver.Server, s *application.Service, cfg CookieConfig) {
	h := handlers{s: s, cfg: cfg}
	session := RequireSession(s)
	srv.Handle("POST /api/auth/signup", http.HandlerFunc(h.signup))
	srv.Handle("POST /api/auth/login", http.HandlerFunc(h.login))
	srv.Handle("POST /api/auth/logout", session(http.HandlerFunc(h.logout)))
	srv.Handle("GET /api/auth/me", session(http.HandlerFunc(h.me)))
	srv.Handle("POST /api/auth/password-reset/request", http.HandlerFunc(h.requestReset))
	srv.Handle("POST /api/auth/password-reset/confirm", http.HandlerFunc(h.confirmReset))
}

type handlers struct {
	s   *application.Service
	cfg CookieConfig
}

type signupRequest struct {
	BusinessName string `json:"business_name"`
	BusinessType string `json:"business_type"`
	Timezone     string `json:"timezone"`
	OwnerName    string `json:"owner_name"`
	Email        string `json:"email"`
	Password     string `json:"password"`
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type resetRequest struct {
	Email string `json:"email"`
}

type resetConfirm struct {
	Token    string `json:"token"`
	Password string `json:"password"`
}

type profileJSON struct {
	User         userJSON         `json:"user"`
	Organization organizationJSON `json:"organization"`
}

type userJSON struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

type organizationJSON struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	BusinessType string `json:"business_type"`
}

func (h handlers) signup(w http.ResponseWriter, r *http.Request) {
	var in signupRequest
	if err := httpserver.DecodeJSON(r, &in); err != nil {
		httpserver.WriteError(w, nil, err)
		return
	}
	sess, err := h.s.SignUp(r.Context(), application.SignUpInput{
		BusinessName: in.BusinessName, BusinessType: in.BusinessType, Timezone: in.Timezone,
		OwnerName: in.OwnerName, Email: in.Email, Password: in.Password,
	})
	if err != nil {
		httpserver.WriteError(w, nil, err)
		return
	}
	h.startSession(w, r, sess, http.StatusCreated)
}

func (h handlers) login(w http.ResponseWriter, r *http.Request) {
	var in loginRequest
	if err := httpserver.DecodeJSON(r, &in); err != nil {
		httpserver.WriteError(w, nil, err)
		return
	}
	sess, err := h.s.Login(r.Context(), in.Email, in.Password)
	if err != nil {
		httpserver.WriteError(w, nil, err)
		return
	}
	h.startSession(w, r, sess, http.StatusOK)
}

// startSession sets the cookie of sess and answers with its profile.
func (h handlers) startSession(w http.ResponseWriter, r *http.Request, sess application.Session, status int) {
	p, err := h.s.Profile(r.Context(), sess.Principal)
	if err != nil {
		httpserver.WriteError(w, nil, err)
		return
	}
	http.SetCookie(w, h.cookie(sess.RawToken, int(h.cfg.TTL.Seconds())))
	httpserver.WriteJSON(w, status, toJSON(p))
}

func (h handlers) logout(w http.ResponseWriter, r *http.Request) {
	// RequireSession already checked that the cookie exists.
	c, _ := r.Cookie(CookieName)
	if err := h.s.Logout(r.Context(), c.Value); err != nil {
		httpserver.WriteError(w, nil, err)
		return
	}
	http.SetCookie(w, h.cookie("", -1))
	w.WriteHeader(http.StatusNoContent)
}

func (h handlers) me(w http.ResponseWriter, r *http.Request) {
	pr, _ := authctx.From(r.Context())
	p, err := h.s.Profile(r.Context(), pr)
	if err != nil {
		httpserver.WriteError(w, nil, err)
		return
	}
	httpserver.WriteJSON(w, http.StatusOK, toJSON(p))
}

// requestReset answers 202 for every well-formed request, whether the email
// exists or the mail could be sent, so the answer reveals neither.
func (h handlers) requestReset(w http.ResponseWriter, r *http.Request) {
	var in resetRequest
	if err := httpserver.DecodeJSON(r, &in); err != nil {
		httpserver.WriteError(w, nil, err)
		return
	}
	if err := h.s.RequestPasswordReset(r.Context(), in.Email); err != nil {
		slog.Default().ErrorContext(r.Context(), "no se pudo enviar la recuperación de contraseña", "error", err)
	}
	w.WriteHeader(http.StatusAccepted)
}

func (h handlers) confirmReset(w http.ResponseWriter, r *http.Request) {
	var in resetConfirm
	if err := httpserver.DecodeJSON(r, &in); err != nil {
		httpserver.WriteError(w, nil, err)
		return
	}
	if err := h.s.ResetPassword(r.Context(), in.Token, in.Password); err != nil {
		httpserver.WriteError(w, nil, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// cookie builds the session cookie; maxAge < 0 deletes it.
//
// Secure comes from COOKIE_SECURE, true by default and false only for local
// development over plain HTTP; gosec G124 flags any Secure that is not a
// literal true.
func (h handlers) cookie(value string, maxAge int) *http.Cookie {
	return &http.Cookie{ //nolint:gosec // G124: Secure is configurable by design (COOKIE_SECURE, default true).
		Name:     CookieName,
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   h.cfg.Secure,
	}
}

func toJSON(p application.Profile) profileJSON {
	return profileJSON{
		User: userJSON{ID: p.User.ID.String(), Name: p.User.Name, Email: p.User.Email},
		Organization: organizationJSON{
			ID: p.Organization.ID.String(), Name: p.Organization.Name, BusinessType: p.Organization.BusinessType,
		},
	}
}
