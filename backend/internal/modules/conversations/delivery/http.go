package delivery

import (
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/ARamosA0/WP_CRM/backend/internal/modules/conversations/application"
	"github.com/ARamosA0/WP_CRM/backend/internal/modules/conversations/domain"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/httpserver"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/apperr"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/authctx"
)

// Register adds the Chats routes to srv, each behind requireSession, which
// must put the caller's authctx.Principal in the request context:
//
//	GET /api/conversations                 the conversations, most recent first
//	GET /api/conversations/{id}/messages   the messages of one, oldest first
//
// The app polls them while Chats is on screen.
func Register(srv *httpserver.Server, s *application.Service, requireSession func(http.Handler) http.Handler) {
	h := handlers{s: s}
	srv.Handle("GET /api/conversations", requireSession(http.HandlerFunc(h.list)))
	srv.Handle("GET /api/conversations/{id}/messages", requireSession(http.HandlerFunc(h.messages)))
}

type handlers struct {
	s *application.Service
}

type messageJSON struct {
	ID        string    `json:"id"`
	Direction string    `json:"direction"`
	Type      string    `json:"type"`
	Text      string    `json:"text"`
	SentAt    time.Time `json:"sent_at"`
}

type conversationJSON struct {
	ID           string      `json:"id"`
	ContactName  string      `json:"contact_name"`
	ContactPhone string      `json:"contact_phone,omitempty"`
	LastMessage  messageJSON `json:"last_message"`
}

func toMessageJSON(m domain.Message) messageJSON {
	return messageJSON{ID: m.ID.String(), Direction: string(m.Direction), Type: m.Type, Text: m.Text, SentAt: m.SentAt.UTC()}
}

func (h handlers) list(w http.ResponseWriter, r *http.Request) {
	p, ok := authctx.From(r.Context())
	if !ok {
		httpserver.WriteError(w, nil, errNoSession())
		return
	}
	list, err := h.s.List(r.Context(), p)
	if err != nil {
		httpserver.WriteError(w, nil, err)
		return
	}
	out := make([]conversationJSON, 0, len(list))
	for _, c := range list {
		out = append(out, conversationJSON{
			ID:           c.ID.String(),
			ContactName:  c.ContactName,
			ContactPhone: c.ContactPhone,
			LastMessage:  toMessageJSON(c.LastMessage),
		})
	}
	httpserver.WriteJSON(w, http.StatusOK, map[string]any{"conversations": out})
}

func (h handlers) messages(w http.ResponseWriter, r *http.Request) {
	p, ok := authctx.From(r.Context())
	if !ok {
		httpserver.WriteError(w, nil, errNoSession())
		return
	}
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httpserver.WriteError(w, nil, application.ErrNotFound())
		return
	}
	ms, err := h.s.Messages(r.Context(), p, id)
	if err != nil {
		httpserver.WriteError(w, nil, err)
		return
	}
	out := make([]messageJSON, 0, len(ms))
	for _, m := range ms {
		out = append(out, toMessageJSON(m))
	}
	httpserver.WriteJSON(w, http.StatusOK, map[string]any{"messages": out})
}

// errNoSession is returned, like in organizations, when a route runs
// without a principal.
func errNoSession() error {
	return apperr.Unauthorized("auth.unauthenticated", "Inicia sesión para continuar.")
}
