package adversarial_test

import (
	"bufio"
	"net"
	netmail "net/mail"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ARamosA0/WP_CRM/backend/internal/shared/notifications"
)

// Every owner of the business gets one email; sellers and the owners of
// other businesses get none.
func TestAdvCorreo_CadaDuenoRecibeUnoYNadieMas(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	_, org := e.signupAs("lupita@mail.pe", "Lupita", "Lupita")
	_, other := e.signup("beto@mail.pe", "Bodega Beto")
	e.connectRaw(org, "waba-a", "pn-a", time.Now().Add(-time.Hour))
	e.connectRaw(other, "waba-b", "pn-b", time.Now().Add(-time.Hour))
	e.member(org, "owner", "Socia", "socia@mail.pe")
	e.member(org, "seller", "Pepe", "pepe@mail.pe")
	// Beto owns his business and sells for Lupita: he is not her owner.
	var beto string
	if err := e.db.Owner.QueryRow(t.Context(), `SELECT id::text FROM users WHERE email = 'beto@mail.pe'`).Scan(&beto); err != nil {
		t.Fatal(err)
	}
	e.exec(`INSERT INTO memberships (organization_id, user_id, role, available, in_rotation) VALUES ($1, $2, 'seller', true, true)`, org, beto)

	e.receive(accountUpdates(t, removed("waba-a", time.Now(), "PRIMARY_INACTIVITY")))

	for addr, want := range map[string]int{"lupita@mail.pe": 1, "socia@mail.pe": 1, "pepe@mail.pe": 0, "beto@mail.pe": 0} {
		if got := len(e.mail.to(addr)); got != want {
			t.Errorf("%s recibió %d correos, se esperaba %d", addr, got, want)
		}
	}
	for _, m := range e.mail.mails() {
		if !strings.Contains(m.body, appOrigin+"/mas/whatsapp") || !strings.Contains(m.body, "14 días") {
			t.Errorf("correo a %s sin el enlace o la razón: %q", m.to, m.body)
		}
	}
}

// The mail server fails once for the second owner and the delivery is
// retried: the first owner, who already got the email, must not get it
// again.
func TestAdvCorreo_UnaFallaPasajeraConUnDuenoNoDuplicaElCorreoDelOtro(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	_, org := e.signupAs("lupita@mail.pe", "Lupita", "Lupita")
	e.connectRaw(org, "waba-a", "pn-a", time.Now().Add(-time.Hour))
	e.member(org, "owner", "Socia", "socia@mail.pe")
	e.mail.fail = func(to string, attempt int) error {
		if to == "socia@mail.pe" && attempt == 1 {
			return errSMTP
		}
		return nil
	}

	e.receive(accountUpdates(t, removed("waba-a", time.Now(), "PRIMARY_INACTIVITY")))

	if got := len(e.mail.to("socia@mail.pe")); got != 1 {
		t.Errorf("la socia recibió %d correos, se esperaba 1 (tras el reintento)", got)
	}
	if got := len(e.mail.to("lupita@mail.pe")); got != 1 {
		t.Errorf("Lupita recibió %d correos por la misma desconexión, se esperaba 1", got)
	}
}

// The mail server always refuses the address of the first owner (a mailbox
// that no longer exists): the other owner must still be told.
func TestAdvCorreo_UnDuenoConCorreoRechazadoNoDejaSinAvisoAlOtro(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	_, org := e.signupAs("lupita@mail.pe", "Lupita", "Lupita")
	e.connectRaw(org, "waba-a", "pn-a", time.Now().Add(-time.Hour))
	e.member(org, "owner", "Socia", "socia@mail.pe")
	e.mail.fail = func(to string, _ int) error {
		if to == "lupita@mail.pe" {
			return errSMTP
		}
		return nil
	}

	e.receive(accountUpdates(t, removed("waba-a", time.Now(), "PRIMARY_INACTIVITY")))
	_ = e.pump()

	if got := len(e.mail.to("socia@mail.pe")); got != 1 {
		t.Errorf("la socia recibió %d correos, se esperaba 1; entregas: %q", got, e.notDone())
	}
}

// The email failing does not stop the disconnection from being applied,
// nor holds back the email of another business.
func TestAdvCorreo_ElCorreoQueFallaNoFrenaNadaMas(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	_, a := e.signupAs("ana@mail.pe", "Negocio A", "Ana")
	_, b := e.signupAs("beto@mail.pe", "Negocio B", "Beto")
	e.connectRaw(a, "waba-a", "pn-a", time.Now().Add(-time.Hour))
	e.connectRaw(b, "waba-b", "pn-b", time.Now().Add(-time.Hour))
	e.mail.fail = func(to string, _ int) error {
		if to == "ana@mail.pe" {
			return errSMTP
		}
		return nil
	}
	e.receive(accountUpdates(t, removed("waba-a", time.Now(), "PRIMARY_INACTIVITY")))
	e.receive(accountUpdates(t, removed("waba-b", time.Now(), "PRIMARY_INACTIVITY")))
	if !e.conn(a).disconnected() {
		t.Error("el número de A no quedó desconectado porque su correo falló")
	}
	if got := len(e.mail.to("beto@mail.pe")); got != 1 {
		t.Errorf("Beto recibió %d correos, se esperaba 1", got)
	}
}

// Disconnected, reconnected by Meta, disconnected again: two emails.
// Reasons Meta writes that NIMBRA does not know never reach the email as
// they are.
func TestAdvCorreo_CadaDesconexionNuevaAvisaYLasRazonesRarasNoSeCopian(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	_, org := e.signupAs("lupita@mail.pe", "Lupita", "Lupita")
	e.connectRaw(org, "waba-a", "pn-a", time.Now().Add(-time.Hour))
	t0 := time.Now().Add(-10 * time.Minute)
	raro := "PRIMARY_INACTIVITY\r\nBcc: intruso@evil.example <a href=https://evil.example>"
	e.receive(accountUpdates(t, removed("waba-a", t0, raro)))
	e.receive(accountUpdates(t, reconnected("waba-a", t0.Add(time.Minute))))
	e.receive(accountUpdates(t, removed("waba-a", t0.Add(2*time.Minute), "PRIMARY_INACTIVITY")))
	got := e.mail.to("lupita@mail.pe")
	if len(got) != 2 {
		t.Fatalf("%d correos, se esperaban 2", len(got))
	}
	if strings.Contains(got[0].body, "evil.example") || strings.Contains(got[0].body, "Bcc") {
		t.Errorf("la razón de Meta llegó cruda al correo: %q", got[0].body)
	}
}

// The mail server is down when Meta disconnects the number; by the time
// the email is retried, Meta already reconnected it. The owner must not get
// "Tu WhatsApp se desconectó" for a number that is connected.
func TestAdvCorreo_NoAvisaUnaDesconexionQueYaSeArreglo(t *testing.T) {
	t.Parallel()
	e := newEnvWith(t, envOpt{backoff: func(int) time.Duration { return time.Hour }})
	_, org := e.signupAs("lupita@mail.pe", "Lupita", "Lupita")
	e.connectRaw(org, "waba-a", "pn-a", time.Now().Add(-time.Hour))
	down := true
	var mu sync.Mutex
	e.mail.fail = func(string, int) error {
		mu.Lock()
		defer mu.Unlock()
		if down {
			return errSMTP
		}
		return nil
	}
	t0 := time.Now().Add(-10 * time.Minute)
	e.receive(accountUpdates(t, removed("waba-a", t0, "PRIMARY_INACTIVITY")))
	e.receive(accountUpdates(t, reconnected("waba-a", t0.Add(time.Minute))))
	if e.conn(org).disconnected() {
		t.Fatal("preparación: no se reconectó")
	}
	mu.Lock()
	down = false
	mu.Unlock()
	// The hour of the backoff goes by.
	e.exec(`UPDATE event_deliveries SET next_attempt_at = now() WHERE status = 'pending'`)
	_ = e.pump()
	if got := e.mail.to("lupita@mail.pe"); len(got) != 0 {
		t.Errorf("con el número ya conectado, llegó: %q", got[0].subject)
	}
}

// --- a minimal SMTP server, to see what NIMBRA really sends ---

type smtpTx struct {
	from string
	rcpt []string
	data string
}

type smtpServer struct {
	ln  net.Listener
	mu  sync.Mutex
	txs []smtpTx
}

func newSMTPServer(t *testing.T) *smtpServer {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := &smtpServer{ln: ln}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go s.serve(c)
		}
	}()
	return s
}

func (s *smtpServer) serve(c net.Conn) {
	defer func() { _ = c.Close() }()
	_ = c.SetDeadline(time.Now().Add(10 * time.Second))
	r := bufio.NewReader(c)
	w := func(line string) { _, _ = c.Write([]byte(line + "\r\n")) }
	w("220 prueba ESMTP")
	var tx smtpTx
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		cmd := strings.ToUpper(strings.TrimRight(line, "\r\n"))
		switch {
		case strings.HasPrefix(cmd, "EHLO"), strings.HasPrefix(cmd, "HELO"):
			w("250 prueba")
		case strings.HasPrefix(cmd, "MAIL FROM:"):
			tx = smtpTx{from: strings.TrimRight(line[10:], "\r\n")}
			w("250 ok")
		case strings.HasPrefix(cmd, "RCPT TO:"):
			tx.rcpt = append(tx.rcpt, strings.TrimRight(line[8:], "\r\n"))
			w("250 ok")
		case cmd == "DATA":
			w("354 adelante")
			var b strings.Builder
			for {
				l, err := r.ReadString('\n')
				if err != nil {
					return
				}
				if l == ".\r\n" {
					break
				}
				l = strings.TrimPrefix(l, ".")
				b.WriteString(l)
			}
			tx.data = b.String()
			s.mu.Lock()
			s.txs = append(s.txs, tx)
			s.mu.Unlock()
			w("250 guardado")
		case cmd == "QUIT":
			w("221 chau")
			return
		default:
			w("250 ok")
		}
	}
}

func (s *smtpServer) transactions() []smtpTx {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]smtpTx(nil), s.txs...)
}

// The name of the owner and the number come from people and from Meta: with
// line breaks, "Bcc:" lines and the end of the SMTP data in them, the
// email still goes to the owner only, with no header added, as one message.
func TestAdvCorreo_NombresYNumerosRarosNoInyectanCabecerasNiDestinatarios(t *testing.T) {
	t.Parallel()
	smtp := newSMTPServer(t)
	e := newEnvWith(t, envOpt{mailer: notifications.NewSMTPMailer(smtp.ln.Addr().String(), "no-responder@nimbra.pe")})
	_, org := e.signupAs("lupita@mail.pe", "Lupita", "Lupita")
	e.connectRaw(org, "waba-a", "pn-a", time.Now().Add(-time.Hour))
	evil := "Ana\r\nBcc: intruso@evil.example\r\nSubject: premio\r\n\r\n.\r\nMAIL FROM:<x@evil.example>\r\nRCPT TO:<intruso@evil.example>\r\nDATA\r\n"
	e.exec(`UPDATE users SET name = $1 WHERE email = 'lupita@mail.pe'`, evil)
	e.exec(`UPDATE channels_whatsapp_numbers SET display_phone_number = $1 WHERE organization_id = $2`,
		"+51 987\nBcc: otro@evil.example\n.\n", org)

	e.receive(accountUpdates(t, removed("waba-a", time.Now(), "PRIMARY_INACTIVITY")))

	txs := smtp.transactions()
	if len(txs) != 1 {
		t.Fatalf("%d mensajes SMTP, se esperaba 1: %+v", len(txs), txs)
	}
	if len(txs[0].rcpt) != 1 || !strings.Contains(txs[0].rcpt[0], "lupita@mail.pe") {
		t.Errorf("destinatarios = %q, se esperaba solo lupita@mail.pe", txs[0].rcpt)
	}
	msg, err := netmail.ReadMessage(strings.NewReader(txs[0].data))
	if err != nil {
		t.Fatalf("el mensaje no se lee: %v\n%s", err, txs[0].data)
	}
	if msg.Header.Get("Bcc") != "" || msg.Header.Get("Cc") != "" || strings.Contains(msg.Header.Get("Subject"), "premio") {
		t.Errorf("cabeceras inyectadas: %v", msg.Header)
	}
	if nd := e.notDone(); len(nd) != 0 {
		t.Errorf("entregas sin terminar: %q", nd)
	}
}
