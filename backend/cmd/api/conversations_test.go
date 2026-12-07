package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	convapp "github.com/ARamosA0/WP_CRM/backend/internal/modules/conversations/application"
	convinfra "github.com/ARamosA0/WP_CRM/backend/internal/modules/conversations/infrastructure"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/database"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/messages"
)

// Chats through the API. The messages are kept as the workers keep them,
// with the conversations use case. Every identifier of this file starts
// with cv so it cannot clash with the other files of the package.

var cvT0 = time.Date(2026, 12, 7, 15, 0, 0, 0, time.UTC)

// cvReceive keeps a message from contact to the business orgID, as the
// workers do when it arrives.
func cvReceive(t *testing.T, e *wtEnv, orgID string, wamid string, c messages.Contact, typ, text string, at time.Time) {
	t.Helper()
	m := database.NewTxManager(e.db.App)
	s := convapp.NewService(convinfra.NewPostgresRepository(m), m, time.Now)
	err := s.RecordIncoming(t.Context(), uuid.MustParse(orgID), messages.Received{
		WAMID: wamid, PhoneNumberID: "pn", Contact: c, Type: typ, Text: text, SentAt: at,
	})
	if err != nil {
		t.Fatalf("RecordIncoming: %v", err)
	}
}

var (
	cvRosa  = messages.Contact{WhatsAppID: "PE.111", Phone: "51911222333", ProfileName: "Rosa Quispe"}
	cvMario = messages.Contact{WhatsAppID: "PE.222", ProfileName: "Mario"}
)

type cvLastMessage struct {
	Direction string    `json:"direction"`
	Type      string    `json:"type"`
	Text      string    `json:"text"`
	SentAt    time.Time `json:"sent_at"`
}

type cvConversation struct {
	ID           string        `json:"id"`
	ContactName  string        `json:"contact_name"`
	ContactPhone string        `json:"contact_phone"`
	LastMessage  cvLastMessage `json:"last_message"`
}

type cvMessage struct {
	ID        string    `json:"id"`
	Direction string    `json:"direction"`
	Type      string    `json:"type"`
	Text      string    `json:"text"`
	SentAt    time.Time `json:"sent_at"`
}

func cvDecode[T any](t *testing.T, rec *httptest.ResponseRecorder, what string) T {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("%s = %d (%s), want 200", what, rec.Code, rec.Body)
	}
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("%s: body %q: %v", what, rec.Body, err)
	}
	return v
}

func (e *wtEnv) cvList(t *testing.T, raw string) []cvConversation {
	t.Helper()
	return cvDecode[struct {
		Conversations []cvConversation `json:"conversations"`
	}](t, e.do(http.MethodGet, "/api/conversations", "", wtWithCookie(raw)), "GET /api/conversations").Conversations
}

func (e *wtEnv) cvMessages(t *testing.T, raw, id string) []cvMessage {
	t.Helper()
	return cvDecode[struct {
		Messages []cvMessage `json:"messages"`
	}](t, e.do(http.MethodGet, "/api/conversations/"+id+"/messages", "", wtWithCookie(raw)), "GET messages").Messages
}

// Chats lists the conversations, the most recent first, each with its last
// message; a conversation shows its messages in order.
func TestConversations_ListMostRecentFirstAndShowTheMessages(t *testing.T) {
	e := newWtEnv(t, nil)
	raw, org := e.signup(t, "ana@mail.com")
	if got := e.cvList(t, raw); len(got) != 0 {
		t.Fatalf("sin mensajes = %+v, want empty list", got)
	}

	cvReceive(t, e, org, "wamid.1", cvRosa, "text", "Hola", cvT0)
	cvReceive(t, e, org, "wamid.2", cvMario, "image", "", cvT0.Add(time.Minute))
	cvReceive(t, e, org, "wamid.3", cvRosa, "text", "¿Tienen talla 38?", cvT0.Add(2*time.Minute))

	list := e.cvList(t, raw)
	if len(list) != 2 {
		t.Fatalf("conversaciones = %+v, want 2", list)
	}
	rosa, mario := list[0], list[1]
	if rosa.ContactName != "Rosa Quispe" || rosa.ContactPhone != "51911222333" ||
		rosa.LastMessage.Text != "¿Tienen talla 38?" || rosa.LastMessage.Type != "text" || rosa.LastMessage.Direction != "in" ||
		!rosa.LastMessage.SentAt.Equal(cvT0.Add(2*time.Minute)) {
		t.Fatalf("primera = %+v, want Rosa with her last message", rosa)
	}
	if mario.ContactName != "Mario" || mario.ContactPhone != "" || mario.LastMessage.Type != "image" {
		t.Fatalf("segunda = %+v, want Mario without phone and a photo", mario)
	}

	msgs := e.cvMessages(t, raw, rosa.ID)
	if len(msgs) != 2 || msgs[0].Text != "Hola" || msgs[1].Text != "¿Tienen talla 38?" || msgs[0].Direction != "in" {
		t.Fatalf("mensajes de Rosa = %+v, want Hola then ¿Tienen talla 38?", msgs)
	}
}

// A business never sees another's conversations, not even by guessing an
// id.
func TestConversations_ABusinessNeverSeesAnothersConversations(t *testing.T) {
	e := newWtEnv(t, nil)
	ana, anaOrg := e.signup(t, "ana@mail.com")
	beto, betoOrg := e.signup(t, "beto@mail.com")
	cvReceive(t, e, anaOrg, "wamid.a", cvRosa, "text", "Hola Ana", cvT0)
	cvReceive(t, e, betoOrg, "wamid.b", cvMario, "text", "Hola Beto", cvT0)

	anaList := e.cvList(t, ana)
	if len(anaList) != 1 || anaList[0].ContactName != "Rosa Quispe" {
		t.Fatalf("Ana ve %+v, want only Rosa", anaList)
	}
	betoList := e.cvList(t, beto)
	if len(betoList) != 1 || betoList[0].ContactName != "Mario" {
		t.Fatalf("Beto ve %+v, want only Mario", betoList)
	}
	wtAssertError(t, e.do(http.MethodGet, "/api/conversations/"+betoList[0].ID+"/messages", "", wtWithCookie(ana)),
		http.StatusNotFound, "conversation.not_found", "Ana pide la conversación de Beto")
	wtAssertError(t, e.do(http.MethodGet, "/api/conversations/no-es-un-id/messages", "", wtWithCookie(ana)),
		http.StatusNotFound, "conversation.not_found", "id inválido")
	if rec := e.do(http.MethodGet, "/api/conversations", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("sin sesión = %d, want 401", rec.Code)
	}
}
