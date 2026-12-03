package notifications_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/textproto"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ARamosA0/WP_CRM/backend/internal/shared/notifications"
)

var _ notifications.Mailer = (*notifications.SMTPMailer)(nil)

const from = "no-responder@wacrm.example"

// ------------------------------------------------------- test SMTP server

// envelope is what the test server received in one SMTP transaction.
type envelope struct {
	from string
	rcpt []string
	data string // after DATA, dot-unstuffed, with "\n" line endings
}

// smtpServer speaks just enough SMTP (EHLO/HELO, MAIL, RCPT, DATA, RSET,
// NOOP, QUIT) to receive a message from net/smtp.
type smtpServer struct {
	ln         net.Listener
	addr       string
	rejectRcpt bool
	got        chan envelope
	mu         sync.Mutex
	conns      int
}

var (
	mailFromRE = regexp.MustCompile(`(?i)^MAIL FROM:\s*<([^>]*)>`)
	rcptToRE   = regexp.MustCompile(`(?i)^RCPT TO:\s*<([^>]*)>`)
)

func startSMTP(t *testing.T, rejectRcpt bool) *smtpServer {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("abrir el servidor SMTP de prueba: %v", err)
	}
	s := &smtpServer{ln: ln, addr: ln.Addr().String(), rejectRcpt: rejectRcpt, got: make(chan envelope, 4)}
	t.Cleanup(func() { _ = ln.Close() })
	go s.serve()
	return s
}

func (s *smtpServer) serve() {
	for {
		c, err := s.ln.Accept()
		if err != nil {
			return
		}
		s.mu.Lock()
		s.conns++
		s.mu.Unlock()
		go s.handle(c)
	}
}

func (s *smtpServer) handle(c net.Conn) {
	defer func() { _ = c.Close() }()
	_ = c.SetDeadline(time.Now().Add(10 * time.Second))
	tp := textproto.NewConn(c)
	reply := func(line string) bool { return tp.PrintfLine("%s", line) == nil }
	if !reply("220 prueba.local ESMTP") {
		return
	}
	var env envelope
	for {
		line, err := tp.ReadLine()
		if err != nil {
			return
		}
		upper := strings.ToUpper(line)
		switch {
		case strings.HasPrefix(upper, "EHLO"):
			if !reply("250-prueba.local") || !reply("250 8BITMIME") {
				return
			}
		case strings.HasPrefix(upper, "HELO"):
			reply("250 prueba.local")
		case strings.HasPrefix(upper, "MAIL FROM:"):
			m := mailFromRE.FindStringSubmatch(line)
			if m == nil {
				reply("501 sintaxis")
				continue
			}
			env = envelope{from: m[1]}
			reply("250 OK")
		case strings.HasPrefix(upper, "RCPT TO:"):
			m := rcptToRE.FindStringSubmatch(line)
			if m == nil {
				reply("501 sintaxis")
				continue
			}
			if s.rejectRcpt {
				reply("550 buzón inexistente")
				continue
			}
			env.rcpt = append(env.rcpt, m[1])
			reply("250 OK")
		case upper == "DATA":
			if !reply("354 adelante") {
				return
			}
			data, err := tp.ReadDotBytes()
			if err != nil {
				return
			}
			env.data = string(data)
			s.got <- env
			reply("250 OK")
		case upper == "RSET":
			env = envelope{}
			reply("250 OK")
		case upper == "NOOP":
			reply("250 OK")
		case upper == "QUIT":
			reply("221 adiós")
			return
		default:
			reply("502 no implementado")
		}
	}
}

func (s *smtpServer) wait(t *testing.T) envelope {
	t.Helper()
	select {
	case env := <-s.got:
		return env
	case <-time.After(5 * time.Second):
		t.Fatal("el servidor SMTP de prueba no recibió ningún mensaje")
		return envelope{}
	}
}

func (s *smtpServer) connections() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.conns
}

// assertNoConnection checks that nobody connected to ln, which nobody
// serves: a connection made by Send would be waiting in the backlog.
func assertNoConnection(t *testing.T, ln net.Listener, what string) {
	t.Helper()
	tl, ok := ln.(*net.TCPListener)
	if !ok {
		t.Fatalf("prueba mal escrita: %T no es *net.TCPListener", ln)
	}
	_ = tl.SetDeadline(time.Now().Add(200 * time.Millisecond))
	c, err := tl.Accept()
	if err == nil {
		_ = c.Close()
		t.Fatalf("%s: Send se conectó al servidor; debía rechazarse antes de conectar", what)
	}
}

// ---------------------------------------------------------------- helpers

func decodeBody(t *testing.T, msg *mail.Message) string {
	t.Helper()
	raw, err := io.ReadAll(msg.Body)
	if err != nil {
		t.Fatalf("leer el cuerpo: %v", err)
	}
	var out []byte
	switch cte := strings.ToLower(strings.TrimSpace(msg.Header.Get("Content-Transfer-Encoding"))); cte {
	case "", "7bit", "8bit":
		out = raw
	case "quoted-printable":
		if out, err = io.ReadAll(quotedprintable.NewReader(bytes.NewReader(raw))); err != nil {
			t.Fatalf("decodificar quoted-printable: %v", err)
		}
	case "base64":
		clean := strings.NewReplacer("\r", "", "\n", "").Replace(string(raw))
		if out, err = base64.StdEncoding.DecodeString(clean); err != nil {
			t.Fatalf("decodificar base64: %v", err)
		}
	default:
		t.Fatalf("Content-Transfer-Encoding %q inesperado", cte)
	}
	return strings.ReplaceAll(string(out), "\r\n", "\n")
}

func send(ctx context.Context, t *testing.T, m *notifications.SMTPMailer, to, subject, body string) error {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- m.Send(ctx, to, subject, body) }()
	select {
	case err := <-done:
		return err
	case <-time.After(5 * time.Second):
		t.Fatal("Send no terminó en 5 s")
		return nil
	}
}

// ------------------------------------------------------------------ tests

// A real conversation with an SMTP server. Catches a wrong envelope (the
// mail goes nowhere or to someone else), missing or wrong headers, a
// non-ASCII subject sent raw (mail clients show mojibake), a body that is
// not UTF-8 plain text, and a body without dot-stuffing (a line with a
// single "." would cut the message).
func TestSMTPMailer_SendsAPlainTextUTF8Message(t *testing.T) {
	srv := startSMTP(t, false)
	m := notifications.NewSMTPMailer(srv.addr, from)
	const subject = "Restablece tu contraseña"
	body := "Hola Ana:\n\nPara crear una contraseña nueva abre este enlace:\n" +
		"https://app.wacrm.example/restablecer?token=AbC-_123xyz\n" +
		".\n..empieza con dos puntos\n" +
		"Si no lo pediste, ignora este correo. ¡Gracias!\n"
	if err := send(t.Context(), t, m, "ana@mail.com", subject, body); err != nil {
		t.Fatalf("Send: %v", err)
	}
	env := srv.wait(t)

	if env.from != from {
		t.Fatalf("MAIL FROM = %q, se esperaba %q", env.from, from)
	}
	if len(env.rcpt) != 1 || env.rcpt[0] != "ana@mail.com" {
		t.Fatalf("RCPT TO = %q, se esperaba exactamente [ana@mail.com]", env.rcpt)
	}

	msg, err := mail.ReadMessage(strings.NewReader(env.data))
	if err != nil {
		t.Fatalf("el mensaje no es un correo válido: %v\n%s", err, env.data)
	}
	h := msg.Header
	if a, err := mail.ParseAddress(h.Get("From")); err != nil || a.Address != from {
		t.Fatalf("From = %q (%v), se esperaba %s", h.Get("From"), err, from)
	}
	if a, err := mail.ParseAddress(h.Get("To")); err != nil || a.Address != "ana@mail.com" {
		t.Fatalf("To = %q (%v), se esperaba ana@mail.com", h.Get("To"), err)
	}
	rawSubject := h.Get("Subject")
	if strings.IndexFunc(rawSubject, func(r rune) bool { return r > 127 }) >= 0 {
		t.Fatalf("Subject %q va sin codificar; una cabecera con no ASCII debe ir en MIME (RFC 2047)", rawSubject)
	}
	if got, err := new(mime.WordDecoder).DecodeHeader(rawSubject); err != nil || got != subject {
		t.Fatalf("Subject decodificado = %q (%v), se esperaba %q", got, err, subject)
	}
	if _, err := h.Date(); err != nil {
		t.Fatalf("Date = %q: %v", h.Get("Date"), err)
	}
	mt, params, err := mime.ParseMediaType(h.Get("Content-Type"))
	if err != nil || mt != "text/plain" || !strings.EqualFold(params["charset"], "utf-8") {
		t.Fatalf("Content-Type = %q, se esperaba text/plain; charset=UTF-8", h.Get("Content-Type"))
	}
	if got := decodeBody(t, msg); strings.TrimRight(got, "\n") != strings.TrimRight(body, "\n") {
		t.Fatalf("cuerpo recibido:\n%q\nse esperaba:\n%q", got, body)
	}
}

// An ASCII subject arrives as it is (encoded or not, it must decode to the
// same text).
func TestSMTPMailer_ASCIISubject(t *testing.T) {
	srv := startSMTP(t, false)
	m := notifications.NewSMTPMailer(srv.addr, from)
	if err := send(t.Context(), t, m, "beto@mail.com", "Bienvenido", "Hola"); err != nil {
		t.Fatalf("Send: %v", err)
	}
	msg, err := mail.ReadMessage(strings.NewReader(srv.wait(t).data))
	if err != nil {
		t.Fatalf("el mensaje no es un correo válido: %v", err)
	}
	if got, err := new(mime.WordDecoder).DecodeHeader(msg.Header.Get("Subject")); err != nil || got != "Bienvenido" {
		t.Fatalf("Subject = %q (%v), se esperaba Bienvenido", got, err)
	}
}

// A CR or LF in To or Subject would let the caller add headers (a Bcc to
// an attacker, for example). Catches a mailer that writes them through, or
// that connects before checking.
func TestSMTPMailer_HeaderInjectionIsRejectedWithoutConnecting(t *testing.T) {
	cases := []struct{ why, to, subject string }{
		{"CRLF en To", "ana@mail.com\r\nBcc: espia@evil.example", "Hola"},
		{"LF en To", "ana@mail.com\nBcc: espia@evil.example", "Hola"},
		{"CR en To", "ana@mail.com\rBcc: espia@evil.example", "Hola"},
		{"CRLF en Subject", "ana@mail.com", "Hola\r\nBcc: espia@evil.example"},
		{"LF en Subject", "ana@mail.com", "Hola\nBcc: espia@evil.example"},
		{"CR en Subject", "ana@mail.com", "Hola\rBcc: espia@evil.example"},
	}
	for _, c := range cases {
		t.Run(c.why, func(t *testing.T) {
			ln, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = ln.Close() })
			m := notifications.NewSMTPMailer(ln.Addr().String(), from)
			ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
			defer cancel()
			if err := send(ctx, t, m, c.to, c.subject, "cuerpo"); err == nil {
				t.Fatalf("Send(%q, %q) = nil, se esperaba un error", c.to, c.subject)
			}
			assertNoConnection(t, ln, c.why)
		})
	}
}

// Catches a mailer that ignores the context and dials anyway.
func TestSMTPMailer_CanceledContext_DoesNotConnect(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	m := notifications.NewSMTPMailer(ln.Addr().String(), from)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := send(ctx, t, m, "ana@mail.com", "Hola", "cuerpo"); err == nil {
		t.Fatal("Send con el contexto cancelado = nil, se esperaba un error")
	}
	assertNoConnection(t, ln, "contexto cancelado")
}

// A server that accepts the connection and then says nothing must not hang
// the request that sends the mail. Catches a mailer that only uses the
// context to dial and then waits forever.
func TestSMTPMailer_StalledServer_HonorsTheContextDeadline(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var held []net.Conn
	t.Cleanup(func() {
		_ = ln.Close()
		mu.Lock()
		defer mu.Unlock()
		for _, c := range held {
			_ = c.Close()
		}
	})
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			mu.Lock()
			held = append(held, c) // never answers
			mu.Unlock()
		}
	}()
	m := notifications.NewSMTPMailer(ln.Addr().String(), from)
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()
	began := time.Now()
	err = send(ctx, t, m, "ana@mail.com", "Hola", "cuerpo")
	if err == nil {
		t.Fatal("Send contra un servidor mudo = nil, se esperaba un error")
	}
	if d := time.Since(began); d > 3*time.Second {
		t.Fatalf("Send tardó %v con un plazo de 300 ms", d)
	}
}

// Catches a mailer that ignores the server's answers: a rejected recipient
// must be an error, not a silent loss.
func TestSMTPMailer_RejectedRecipientIsAnError(t *testing.T) {
	srv := startSMTP(t, true)
	m := notifications.NewSMTPMailer(srv.addr, from)
	err := send(t.Context(), t, m, "nadie@mail.com", "Hola", "cuerpo")
	if err == nil {
		t.Fatal("Send con el destinatario rechazado (550) = nil, se esperaba un error")
	}
	if srv.connections() != 1 {
		t.Fatalf("el servidor recibió %d conexiones, se esperaba 1", srv.connections())
	}
	var te *textproto.Error
	if errors.As(err, &te) && te.Code != 550 {
		t.Fatalf("código SMTP = %d, se esperaba 550", te.Code)
	}
}
