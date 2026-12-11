package delivery

import (
	"net/http"

	"github.com/ARamosA0/WP_CRM/backend/internal/modules/channels/application"
	"github.com/ARamosA0/WP_CRM/backend/internal/modules/channels/domain"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/httpserver"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/apperr"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/authctx"
)

// Setup is what the browser needs to open Embedded Signup: the Meta app,
// its Embedded Signup configuration and the Graph API version.
type Setup struct {
	AppID        string `json:"app_id"`
	ConfigID     string `json:"config_id"`
	GraphVersion string `json:"graph_version"`
}

// Register adds the WhatsApp connection routes to srv, each behind
// requireSession, which must put the caller's authctx.Principal in the
// request context:
//
//	GET  /api/channels/whatsapp/setup     the Meta app for Embedded Signup
//	GET  /api/channels/whatsapp           the connected number, if any
//	POST /api/channels/whatsapp/connect   connects the number (owner only)
func Register(srv *httpserver.Server, conn *application.ConnectionService, setup Setup, requireSession func(http.Handler) http.Handler) {
	h := handlers{conn: conn}
	srv.Handle("GET /api/channels/whatsapp/setup", requireSession(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		httpserver.WriteJSON(w, http.StatusOK, setup)
	})))
	srv.Handle("GET /api/channels/whatsapp", requireSession(http.HandlerFunc(h.status)))
	srv.Handle("POST /api/channels/whatsapp/connect", requireSession(http.HandlerFunc(h.connect)))
}

type handlers struct {
	conn *application.ConnectionService
}

// connectionJSON is the WhatsApp connection of a business. A business
// without a number is {"connected":false}. Disconnected is true when Meta
// disconnected the number, and PhoneIdle when its phone has gone 10 days
// without sending a message.
type connectionJSON struct {
	Connected          bool   `json:"connected"`
	DisplayPhoneNumber string `json:"display_phone_number,omitempty"`
	VerifiedName       string `json:"verified_name,omitempty"`
	Disconnected       bool   `json:"disconnected,omitempty"`
	PhoneIdle          bool   `json:"phone_idle,omitempty"`
}

func (h handlers) toJSON(n domain.Number) connectionJSON {
	return connectionJSON{
		Connected:          true,
		DisplayPhoneNumber: n.DisplayPhoneNumber,
		VerifiedName:       n.VerifiedName,
		Disconnected:       n.Disconnected(),
		PhoneIdle:          h.conn.PhoneIdle(n),
	}
}

func (h handlers) status(w http.ResponseWriter, r *http.Request) {
	p, ok := authctx.From(r.Context())
	if !ok {
		httpserver.WriteError(w, nil, errNoSession())
		return
	}
	n, ok, err := h.conn.Status(r.Context(), p)
	if err != nil {
		httpserver.WriteError(w, nil, err)
		return
	}
	if !ok {
		httpserver.WriteJSON(w, http.StatusOK, connectionJSON{})
		return
	}
	httpserver.WriteJSON(w, http.StatusOK, h.toJSON(n))
}

type connectRequest struct {
	Code          string `json:"code"`
	WABAID        string `json:"waba_id"`
	PhoneNumberID string `json:"phone_number_id"`
}

func (h handlers) connect(w http.ResponseWriter, r *http.Request) {
	p, ok := authctx.From(r.Context())
	if !ok {
		httpserver.WriteError(w, nil, errNoSession())
		return
	}
	var body connectRequest
	if err := httpserver.DecodeJSON(r, &body); err != nil {
		httpserver.WriteError(w, nil, err)
		return
	}
	n, err := h.conn.Connect(r.Context(), p, application.ConnectInput{
		Code: body.Code, WABAID: body.WABAID, PhoneNumberID: body.PhoneNumberID,
	})
	if err != nil {
		httpserver.WriteError(w, nil, err)
		return
	}
	httpserver.WriteJSON(w, http.StatusOK, h.toJSON(n))
}

// errNoSession is returned, like in organizations, when a route runs
// without a principal.
func errNoSession() error {
	return apperr.Unauthorized("auth.unauthenticated", "Inicia sesión para continuar.")
}
