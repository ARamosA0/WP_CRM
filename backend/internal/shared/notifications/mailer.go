// Package notifications sends messages to people outside the app: for now,
// transactional email.
package notifications

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/smtp"
	"strings"
	"time"
)

// Mailer sends a plain-text email.
type Mailer interface {
	Send(ctx context.Context, to, subject, textBody string) error
}

var _ Mailer = (*SMTPMailer)(nil)

// SMTPMailer sends mail through an SMTP server without authentication or
// TLS, such as Mailpit in local development.
type SMTPMailer struct {
	addr, from string
}

// NewSMTPMailer returns a mailer that sends from the address from through
// the server at addr (host:port).
func NewSMTPMailer(addr, from string) *SMTPMailer {
	return &SMTPMailer{addr: addr, from: from}
}

// Send sends a UTF-8 plain-text message to to. ctx bounds the whole SMTP
// conversation. A header value with CR or LF is rejected before connecting,
// so it cannot inject headers or recipients.
func (m *SMTPMailer) Send(ctx context.Context, to, subject, textBody string) (err error) {
	for _, v := range []string{m.from, to, subject} {
		if strings.ContainsAny(v, "\r\n") {
			return errors.New("enviar correo: una cabecera contiene un salto de línea")
		}
	}
	msg, err := m.message(to, subject, textBody)
	if err != nil {
		return err
	}

	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", m.addr)
	if err != nil {
		return fmt.Errorf("conectar al servidor de correo: %w", err)
	}
	// Closing the connection when ctx ends unblocks any read or write.
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	defer func() {
		if ctx.Err() != nil {
			err = errors.Join(err, ctx.Err())
		}
	}()

	host, _, _ := net.SplitHostPort(m.addr)
	c, err := smtp.NewClient(conn, host)
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("iniciar SMTP: %w", err)
	}
	defer func() { _ = c.Close() }()
	if err := c.Mail(m.from); err != nil {
		return fmt.Errorf("remitente: %w", err)
	}
	if err := c.Rcpt(to); err != nil {
		return fmt.Errorf("destinatario %s: %w", to, err)
	}
	w, err := c.Data()
	if err != nil {
		return fmt.Errorf("iniciar el envío: %w", err)
	}
	if _, err := w.Write(msg); err != nil {
		return fmt.Errorf("enviar el mensaje: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("enviar el mensaje: %w", err)
	}
	return c.Quit()
}

// message builds the headers and the quoted-printable body.
func (m *SMTPMailer) message(to, subject, textBody string) ([]byte, error) {
	var b bytes.Buffer
	fmt.Fprintf(&b, "From: %s\r\n", m.from)
	fmt.Fprintf(&b, "To: %s\r\n", to)
	fmt.Fprintf(&b, "Subject: %s\r\n", mime.QEncoding.Encode("utf-8", subject))
	fmt.Fprintf(&b, "Date: %s\r\n", time.Now().Format(time.RFC1123Z))
	b.WriteString("MIME-Version: 1.0\r\n")
	b.WriteString("Content-Type: text/plain; charset=UTF-8\r\n")
	b.WriteString("Content-Transfer-Encoding: quoted-printable\r\n\r\n")
	qp := quotedprintable.NewWriter(&b)
	if _, err := qp.Write([]byte(textBody)); err != nil {
		return nil, fmt.Errorf("codificar el mensaje: %w", err)
	}
	if err := qp.Close(); err != nil {
		return nil, fmt.Errorf("codificar el mensaje: %w", err)
	}
	return b.Bytes(), nil
}
