package adversarial_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

// runConcurrently runs n requests at once (released together) and returns
// their responses in order.
func runConcurrently(n int, req func(i int) *httptest.ResponseRecorder) []*httptest.ResponseRecorder {
	out := make([]*httptest.ResponseRecorder, n)
	var ready, done sync.WaitGroup
	gate := make(chan struct{})
	ready.Add(n)
	done.Add(n)
	for i := range n {
		go func() {
			defer done.Done()
			ready.Done()
			<-gate
			out[i] = req(i)
		}()
	}
	ready.Wait()
	close(gate)
	done.Wait()
	return out
}

func tally(recs []*httptest.ResponseRecorder) map[string]int {
	m := map[string]int{}
	for _, r := range recs {
		m[fmt.Sprintf("%d %s", r.Code, errCode(r))]++
	}
	return m
}

// Tarea 15: "Registro concurrente con el mismo correo (20 goroutines →
// exactamente 1 éxito)" y Review Focus 1: el duplicado es 409
// auth.email_taken, nunca 500, y no deja un negocio huérfano. Las 20
// variantes difieren en mayúsculas y espacios, así que además se prueba que
// la normalización resiste la carrera.
func TestAdv_ConcurrentSignupSameEmail_ExactlyOneWinsNoOrphans(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	variants := []string{"ana@mail.com", " ANA@mail.com", "Ana@Mail.Com ", "\tana@MAIL.com", "ANA@MAIL.COM"}
	bodies := make([]string, 20)
	for i := range bodies {
		f := signupBody(variants[i%len(variants)])
		f["business_name"] = fmt.Sprintf("Bodega %02d", i)
		bodies[i] = toJSON(t, f)
	}
	recs := runConcurrently(len(bodies), func(i int) *httptest.ResponseRecorder {
		return e.do(http.MethodPost, "/api/auth/signup", bodies[i])
	})
	got := tally(recs)
	want := map[string]int{"201 ": 1, "409 auth.email_taken": 19}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("respuestas = %v, se esperaba %v", got, want)
	}
	expectTotals(t, e, 1)
	if n := e.count(t, `select count(*) from sessions`); n != 1 {
		t.Errorf("sessions: %d filas, se esperaba 1", n)
	}
	if n := e.count(t, `select count(*) from organizations o join memberships m on m.organization_id = o.id
		join users u on u.id = m.user_id join sessions s on s.organization_id = o.id and s.user_id = u.id`); n != 1 {
		t.Errorf("negocio, dueño, membresía y sesión no cuadran: %d filas unidas", n)
	}
}

// §7.7 "Límite de intentos de ingreso" y Tarea 12 "5 fallos por correo en
// 15 min → auth.too_many_attempts (429)": un atacante que manda los
// intentos en paralelo no debe conseguir más de 5 verificaciones de
// contraseña en la ventana. Cada 401 auth.invalid_credentials es una
// contraseña probada; más de 5 significa que el límite se saltó.
func TestAdv_ConcurrentWrongPasswords_CannotExceedFiveTries(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.signup(t, signupBody("victima@mail.pe"))
	const n = 12
	recs := runConcurrently(n, func(i int) *httptest.ResponseRecorder {
		return e.do(http.MethodPost, "/api/auth/login",
			fmt.Sprintf(`{"email":"victima@mail.pe","password":"adivina-%02d"}`, i))
	})
	got := tally(recs)
	tried := got["401 auth.invalid_credentials"]
	blocked := got["429 auth.too_many_attempts"]
	if tried+blocked != n {
		t.Errorf("respuestas inesperadas: %v", got)
	}
	if tried > 5 {
		t.Errorf("se probaron %d contraseñas en paralelo dentro de la ventana (límite 5): %v", tried, got)
	}
	// La correcta, después de la ráfaga, sigue bloqueada.
	expect(t, "login correcto tras la ráfaga", e.login(t, "victima@mail.pe", goodPass),
		http.StatusTooManyRequests, "auth.too_many_attempts")
}

// Tarea 12: "token de un solo uso". Ocho confirmaciones simultáneas con el
// mismo token: exactamente una cambia la contraseña, el resto es
// auth.reset_invalid, y la contraseña que queda es la de la ganadora.
func TestAdv_ConcurrentResetConfirm_SingleUse(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.signup(t, signupBody("carrera@mail.pe"))
	if rec := e.do(http.MethodPost, "/api/auth/password-reset/request", `{"email":"carrera@mail.pe"}`); rec.Code != http.StatusAccepted {
		t.Fatalf("reset request = %d", rec.Code)
	}
	tok := resetToken(t, e, "carrera@mail.pe")
	const n = 8
	pass := func(i int) string { return fmt.Sprintf("clave-nueva-%02d", i) }
	recs := runConcurrently(n, func(i int) *httptest.ResponseRecorder {
		return e.do(http.MethodPost, "/api/auth/password-reset/confirm",
			fmt.Sprintf(`{"token":%q,"password":%q}`, tok, pass(i)))
	})
	winner := -1
	for i, r := range recs {
		switch {
		case r.Code == http.StatusNoContent && winner == -1:
			winner = i
		case r.Code == http.StatusBadRequest && errCode(r) == "auth.reset_invalid":
		default:
			t.Errorf("confirmación %d = %d %s", i, r.Code, r.Body)
		}
	}
	if winner < 0 {
		t.Fatalf("ninguna confirmación ganó: %v", tally(recs))
	}
	if rec := e.login(t, "carrera@mail.pe", pass(winner)); rec.Code != http.StatusOK {
		t.Errorf("login con la clave de la ganadora = %d %s", rec.Code, rec.Body)
	}
	loser := (winner + 1) % n
	expect(t, "login con la clave de una perdedora", e.login(t, "carrera@mail.pe", pass(loser)),
		http.StatusUnauthorized, "auth.invalid_credentials")
}

// Dos dueños de negocios distintos cambian su horario a la vez muchas
// veces: cada negocio termina con su propio horario (§7.4, sin fugas) y
// ninguna petición falla con 500.
func TestAdv_ConcurrentHoursUpdates_StayInTheirBusiness(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	rawA, _ := e.signup(t, signupBody("a@mail.pe"))
	rawB, _ := e.signup(t, signupBody("b@mail.pe"))
	bodyA := `{"monday":[{"open":"07:00","close":"08:00"}]}`
	bodyB := `{"sunday":[{"open":"10:00","close":"11:00"}]}`
	recs := runConcurrently(30, func(i int) *httptest.ResponseRecorder {
		if i%2 == 0 {
			return e.do(http.MethodPut, "/api/organization/hours", bodyA, withCookie(rawA))
		}
		return e.do(http.MethodPut, "/api/organization/hours", bodyB, withCookie(rawB))
	})
	if got := tally(recs); got["204 "] != 30 {
		t.Fatalf("respuestas = %v", got)
	}
	_, hA := e.getOrganization(t, rawA)
	_, hB := e.getOrganization(t, rawB)
	if len(hA["monday"]) != 1 || hA["monday"][0]["open"] != "07:00" || len(hA["sunday"]) != 0 {
		t.Errorf("horario de A = %v", hA)
	}
	if len(hB["sunday"]) != 1 || hB["sunday"][0]["open"] != "10:00" || len(hB["monday"]) != 0 {
		t.Errorf("horario de B = %v", hB)
	}
}
