package adversarial_test

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// dockerGrace is Docker's default stop grace period: after it, SIGKILL.
const dockerGrace = 10 * time.Second

func ownerConn(t *testing.T) *pgx.Conn {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	conn, err := pgx.Connect(ctx, ownerDBURL)
	if err != nil {
		t.Fatalf("conectar a la base como dueño: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close(context.Background()) })
	return conn
}

// stopService runs `docker compose stop svc` (SIGTERM, SIGKILL after the
// grace period) and returns how long it took and the container's state.
func stopService(t *testing.T, svc string) (time.Duration, container) {
	t.Helper()
	start := time.Now()
	mustCompose(t, "stop", svc)
	elapsed := time.Since(start)
	return elapsed, inspectService(t, svc)
}

func startService(t *testing.T, svc, base string) {
	t.Helper()
	mustCompose(t, "start", svc)
	waitHealthz(t, base)
}

// Tarea 23, ataque mínimo: "Contenedor workers recibe SIGTERM con entregas
// en curso". cmd/workers todavía no suscribe manejadores, así que se
// verifica lo que sí aplica: se detiene dentro del plazo de Docker (10 s;
// cmd/workers: "shutdownTimeout stays below Docker's default 10s stop grace
// period") con código 0, y no pierde eventos del outbox: un evento sin
// repartir sigue sin repartir y una entrega en curso de otro proceso
// (otro manejador, plazo vigente) queda intacta.
func TestAdvCompose_Workers_SIGTERM_StopsInTimeWithExitZeroAndKeepsOutbox(t *testing.T) {
	needStack(t)
	ctx := context.Background()
	conn := ownerConn(t)

	evID := uuid.New()
	var seq int64
	err := conn.QueryRow(ctx, `
		insert into outbox_events (id, type, partition_key, occurred_at, payload)
		values ($1, 'adversarial.entrega_sigterm', 'conv-1', now(), '{"n":1}') returning seq`, evID).Scan(&seq)
	if err != nil {
		t.Fatal(err)
	}
	var delID int64
	err = conn.QueryRow(ctx, `
		insert into event_deliveries (event_seq, handler, partition_key, status, attempts, next_attempt_at, locked_until)
		values ($1, 'adversarial.en_curso', 'conv-1', 'processing', 1, now(), now() + interval '5 minutes') returning id`, seq).Scan(&delID)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		c := ownerConn(t)
		_, _ = c.Exec(context.Background(), `delete from event_deliveries where event_seq = $1`, seq)
		_, _ = c.Exec(context.Background(), `delete from outbox_events where seq = $1`, seq)
	})
	var pendingBefore int
	if err := conn.QueryRow(ctx, `select count(*) from outbox_events where fanned_out_at is null`).Scan(&pendingBefore); err != nil {
		t.Fatal(err)
	}

	// Several dispatcher polls (500 ms) happen before the signal.
	time.Sleep(2 * time.Second)
	elapsed, c := stopService(t, "workers")
	logs, _ := compose(ctx, "--profile", "full", "logs", "--no-color", "--tail", "5", "workers")
	t.Cleanup(func() { startService(t, "workers", workersURL) })

	t.Logf("workers se detuvo en %v con código %d", elapsed.Round(time.Millisecond), c.ExitCode)
	if c.Running || c.ExitCode != 0 {
		t.Errorf("workers tras SIGTERM: running=%v código=%d (want 0)\n%s", c.Running, c.ExitCode, logs)
	}
	if elapsed >= dockerGrace {
		t.Errorf("workers tardó %v en detenerse: Docker lo mató con SIGKILL al vencer el plazo de 10 s", elapsed)
	}
	if !strings.Contains(logs, "workers detenido") {
		t.Logf("OBSERVACIÓN: el log de workers no muestra el apagado ordenado:\n%s", logs)
	}

	conn = ownerConn(t) // fresh connection, independent of the workers
	var fanned *time.Time
	if err := conn.QueryRow(ctx, `select fanned_out_at from outbox_events where seq = $1`, seq).Scan(&fanned); err != nil {
		t.Fatalf("el evento %s ya no está en el outbox: %v", evID, err)
	}
	if fanned != nil {
		t.Errorf("workers (sin manejadores) marcó el evento %s como repartido: nadie lo recibirá", evID)
	}
	var status string
	var attempts int
	if err := conn.QueryRow(ctx, `select status, attempts from event_deliveries where id = $1`, delID).Scan(&status, &attempts); err != nil {
		t.Fatalf("la entrega en curso %d desapareció: %v", delID, err)
	}
	if status != "processing" || attempts != 1 {
		t.Errorf("la entrega en curso de otro proceso cambió a status=%s attempts=%d", status, attempts)
	}
	var pendingAfter int
	if err := conn.QueryRow(ctx, `select count(*) from outbox_events where fanned_out_at is null`).Scan(&pendingAfter); err != nil {
		t.Fatal(err)
	}
	if pendingAfter < pendingBefore {
		t.Errorf("eventos sin repartir: %d antes del SIGTERM, %d después", pendingBefore, pendingAfter)
	}

	// Back up: the event is still there for whoever subscribes later.
	startService(t, "workers", workersURL)
	time.Sleep(time.Second)
	if err := conn.QueryRow(ctx, `select fanned_out_at from outbox_events where seq = $1`, seq).Scan(&fanned); err != nil || fanned != nil {
		t.Errorf("tras reiniciar workers el evento quedó fanned_out_at=%v err=%v", fanned, err)
	}
}

// cmd/api y cmd/receptor: "shutdownTimeout stays below Docker's default 10s
// stop grace period". Sin peticiones en curso, SIGTERM los detiene en
// orden: código 0 y antes del plazo.
func TestAdvCompose_APIAndReceptor_SIGTERM_ExitZeroInTime(t *testing.T) {
	needStack(t)
	for _, s := range []struct{ svc, base string }{{"api", apiURL}, {"receptor", receptorURL}} {
		elapsed, c := stopService(t, s.svc)
		t.Logf("%s se detuvo en %v con código %d", s.svc, elapsed.Round(time.Millisecond), c.ExitCode)
		if c.Running || c.ExitCode != 0 || elapsed >= dockerGrace {
			t.Errorf("%s tras SIGTERM: running=%v código=%d en %v (want 0, < %v)", s.svc, c.Running, c.ExitCode, elapsed, dockerGrace)
		}
		startService(t, s.svc, s.base)
	}
	waitStatus(t, appURL+"/api/auth/me", http.StatusUnauthorized, 30*time.Second)
}

// slowUpload opens a POST to the api that announces a body and sends only
// part of it, so the request stays in progress.
func slowUpload(t *testing.T) net.Conn {
	t.Helper()
	conn, err := net.DialTimeout("tcp", "127.0.0.1:8080", 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	_, err = fmt.Fprintf(conn, "POST /api/auth/login HTTP/1.1\r\nHost: localhost\r\nOrigin: %s\r\n"+
		"Content-Type: application/json\r\nContent-Length: 1000\r\n\r\n{\"email\":", appOrigin)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(500 * time.Millisecond)
	return conn
}

func killSignal(t *testing.T, id, sig string) {
	t.Helper()
	mustDocker(t, "kill", "-s", sig, id)
}

// waitExit waits for the container to stop and returns its exit code and
// the time since start.
func waitExit(t *testing.T, id string, start time.Time) (int, time.Duration) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	out, err := docker(ctx, "wait", id)
	if err != nil {
		t.Fatalf("docker wait %s: %v %s", id, err, out)
	}
	code, _ := strconv.Atoi(strings.TrimSpace(out))
	return code, time.Since(start)
}

// Con una subida lenta en curso, la api espera a que termine hasta su
// shutdownTimeout (8 s). Dos promesas escritas en cmd/api/main.go:
// "shutdownTimeout stays below Docker's default 10s stop grace period" (el
// proceso termina solo antes de que Docker lo mate) y "Restore default
// signal handling so a second signal kills the process" (una segunda señal
// lo termina de inmediato, también como PID 1 del contenedor, sin init).
// Que el apagado con una petición colgada termine con código 1 no lo
// prohíbe ningún documento: se reporta.
func TestAdvCompose_API_SIGTERMWithSlowUpload(t *testing.T) {
	needStack(t)
	t.Run("una señal", func(t *testing.T) {
		id := inspectService(t, "api").ID
		slowUpload(t)
		start := time.Now()
		killSignal(t, id, "TERM")
		code, elapsed := waitExit(t, id, start)
		t.Cleanup(func() { startService(t, "api", apiURL) })
		t.Logf("api con una subida lenta: terminó en %v con código %d", elapsed.Round(time.Millisecond), code)
		if elapsed >= dockerGrace {
			t.Errorf("la api tardó %v: Docker la habría matado con SIGKILL", elapsed)
		}
		if code != 0 {
			t.Logf("DUDOSO: con una petición colgada la api sale con código %d tras %v (\"apagado ordenado: context deadline exceeded\")", code, elapsed.Round(time.Second))
		}
	})
	t.Run("segunda señal", func(t *testing.T) {
		id := inspectService(t, "api").ID
		slowUpload(t)
		start := time.Now()
		killSignal(t, id, "TERM")
		time.Sleep(time.Second)
		killSignal(t, id, "TERM")
		code, elapsed := waitExit(t, id, start)
		t.Cleanup(func() { startService(t, "api", apiURL) })
		t.Logf("api con dos señales: terminó en %v con código %d", elapsed.Round(time.Millisecond), code)
		if elapsed > 4*time.Second {
			t.Errorf("la segunda señal no terminó la api: tardó %v (código %d)", elapsed, code)
		}
	})
}

// workers con un cliente HTTP lento en /healthz (anuncia un cuerpo que no
// manda; el servidor de workers no tiene ReadTimeout): el apagado HTTP
// espera los 8 s de shutdownTimeout y después cmd/workers elige con un
// select entre workDone y shutdownCtx.Done(), los dos listos, así que a
// veces registra "los workers no terminaron a tiempo" aunque terminaron al
// instante. Se exige solo lo escrito ("shutdownTimeout stays below Docker's
// default 10s stop grace period"); el código ≠ 0 y el mensaje falso se
// reportan. Hasta 4 intentos, hasta ver el mensaje.
func TestAdvCompose_Workers_SIGTERMWithSlowHTTPClient_Dudoso(t *testing.T) {
	needStack(t)
	for attempt := 1; attempt <= 4; attempt++ {
		id := inspectService(t, "workers").ID
		conn, err := net.DialTimeout("tcp", "127.0.0.1:8082", 5*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := fmt.Fprint(conn, "GET /healthz HTTP/1.1\r\nHost: localhost\r\nContent-Length: 1000\r\n\r\n{"); err != nil {
			t.Fatal(err)
		}
		time.Sleep(500 * time.Millisecond)
		start := time.Now()
		killSignal(t, id, "TERM")
		code, elapsed := waitExit(t, id, start)
		_ = conn.Close()
		logs := mustDocker(t, "logs", "--tail", "3", id)
		startService(t, "workers", workersURL)
		t.Logf("intento %d: workers terminó en %v con código %d", attempt, elapsed.Round(time.Millisecond), code)
		if elapsed >= dockerGrace {
			t.Errorf("workers tardó %v: Docker lo habría matado con SIGKILL", elapsed)
		}
		if code != 0 {
			t.Logf("DUDOSO: con un cliente HTTP colgado workers sale con código %d", code)
		}
		if strings.Contains(logs, "los workers no terminaron a tiempo") {
			t.Logf("DUDOSO: workers registró \"los workers no terminaron a tiempo\" aunque el bucle de trabajo ya había terminado (select con los dos canales listos):\n%s", logs)
			return
		}
	}
}

func waitDBHealthy(t *testing.T) {
	t.Helper()
	id := strings.TrimSpace(mustCompose(t, "ps", "-a", "-q", "db"))
	deadline := time.Now().Add(90 * time.Second)
	for {
		out := strings.TrimSpace(mustDocker(t, "inspect", "-f", "{{.State.Health.Status}}", id))
		if out == "healthy" {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("db no quedó healthy en 90 s (estado %q)", out)
		}
		time.Sleep(time.Second)
	}
}

// Tarea 23, ataque mínimo: "La base de datos se cae y vuelve (los procesos
// se recuperan sin reiniciarse)". Se detiene db (compose stop: apagado
// limpio) y se mata (compose kill: caída), y al volver la api atiende un
// registro y un /me a través de nginx sin que se haya reiniciado ningún
// contenedor; receptor y workers siguen vivos. La sesión creada antes de
// la caída sigue valiendo.
func TestAdvCompose_DatabaseDownAndUp_ProcessesRecoverWithoutRestart(t *testing.T) {
	needStack(t)
	procs := []string{"api", "receptor", "workers", "app"}
	for _, mode := range []string{"stop", "kill"} {
		t.Run(mode, func(t *testing.T) {
			before := map[string]container{}
			for _, p := range procs {
				before[p] = inspectService(t, p)
			}
			oldEmail := uniqueEmail("antes-" + mode)
			oldCookie := mustSignup(t, appURL, oldEmail)
			t.Cleanup(func() {
				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
				defer cancel()
				_, _ = compose(ctx, "start", "db")
				waitDBHealthy(t)
			})

			mustCompose(t, mode, "db")
			start := time.Now()
			st, _, body, err := get(appURL+"/api/auth/me", oldCookie)
			t.Logf("con la base caída: GET /api/auth/me → %d %v %.120s (en %v)", st, err, body, time.Since(start).Round(time.Millisecond))
			if err == nil && st == http.StatusOK {
				t.Errorf("con la base caída /api/auth/me respondió 200")
			}
			_, _, body, _ = postJSON(appURL, "/api/auth/signup", strings.NewReader(`{}`), 2)
			t.Logf("con la base caída: POST /api/auth/signup → %.120s", body)
			time.Sleep(2 * time.Second)
			for _, p := range procs {
				if c := inspectService(t, p); !c.Running {
					t.Errorf("%s murió con la base caída (estado %s, código %d)", p, c.Status, c.ExitCode)
				}
			}

			mustCompose(t, "start", "db")
			waitDBHealthy(t)
			healthyAt := time.Now()

			var cookie *http.Cookie
			var email, last string
			for attempt := 1; ; attempt++ {
				email = uniqueEmail(fmt.Sprintf("despues-%s-%d", mode, attempt))
				c, st, body, err := signup(appURL, email)
				if err == nil && c != nil {
					cookie = c
					t.Logf("la api volvió a registrar %v después de que db quedó healthy (intento %d)", time.Since(healthyAt).Round(time.Millisecond), attempt)
					break
				}
				last = fmt.Sprintf("%d %v %.200s", st, err, body)
				if time.Since(healthyAt) > 30*time.Second {
					t.Fatalf("la api no volvió a registrar en 30 s con la base arriba; último: %s", last)
				}
				time.Sleep(500 * time.Millisecond)
			}
			for _, s := range []struct {
				c     *http.Cookie
				email string
			}{{cookie, email}, {oldCookie, oldEmail}} {
				st, _, body, err := get(appURL+"/api/auth/me", s.c)
				if err != nil || st != http.StatusOK || !strings.Contains(body, s.email) {
					t.Errorf("tras volver la base, /api/auth/me de %s = %d %v %.200s", s.email, st, err, body)
				}
			}

			for _, p := range procs {
				after := inspectService(t, p)
				b := before[p]
				if after.ID != b.ID || after.StartedAt != b.StartedAt || after.RestartCount != 0 || !after.Running {
					t.Errorf("%s se reinició o murió: antes %+v, después %+v", p, b, after)
				}
			}
			waitHealthz(t, apiURL, receptorURL, workersURL)
		})
	}
}
