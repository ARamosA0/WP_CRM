package adversarial_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// needSmokePreconditions skips unless the compose tests are enabled and
// smoke.sh can run: Docker up, the stack of these tests not started yet
// (this file's tests run before it, being sequential and sorted first) and
// every port free.
func needSmokePreconditions(t *testing.T) {
	t.Helper()
	if os.Getenv(composeEnvVar) != "1" {
		t.Skipf("requiere %s=1 (make adversarial-entrega)", composeEnvVar)
	}
	stack.mu.Lock()
	started := stack.started
	stack.mu.Unlock()
	if started {
		t.Skip("el perfil full ya lo levantaron estas pruebas: smoke.sh necesita los puertos libres")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if out, err := docker(ctx, "info"); err != nil {
		t.Skipf("Docker no responde: %s", strings.TrimSpace(out))
	}
	for _, p := range stackPorts {
		if portBusy(p) {
			t.Skipf("el puerto %d está ocupado: estas pruebas necesitan libres %v", p, stackPorts)
		}
	}
}

func smokeCmd(ctx context.Context) (*exec.Cmd, *bytes.Buffer) {
	cmd := exec.CommandContext(ctx, filepath.Join(repoRoot, "scripts", "smoke.sh")) //nolint:gosec // G204: the repository's own script.
	cmd.Dir = repoRoot
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	return cmd, &out
}

func tail(s string, n int) string {
	ls := strings.Split(strings.TrimRight(s, "\n"), "\n")
	return strings.Join(ls[max(0, len(ls)-n):], "\n")
}

// leftovers returns the full-profile containers that exist and the services
// that are running.
func leftovers(t *testing.T) (containers, running []string) {
	t.Helper()
	for _, svc := range fullServices {
		if id := strings.TrimSpace(mustCompose(t, "--profile", "full", "ps", "-a", "-q", svc)); id != "" {
			containers = append(containers, svc)
		}
	}
	return containers, lines(mustCompose(t, "--profile", "full", "ps", "--status", "running", "--services"))
}

// scripts/smoke.sh (Tarea 21): "Al terminar, también si falla, borra los
// contenedores del perfil full que levantó y detiene db y mailpit solo si
// los levantó él. Los volúmenes (los datos de la base) se conservan". Se
// corre tres veces: sin nada levantado, con db ya corriendo para desarrollo
// y cortado con SIGTERM a mitad de camino.
func TestAdvCompose_Smoke_CleansUpOnlyWhatItStarted(t *testing.T) {
	needSmokePreconditions(t)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		_, _ = compose(ctx, append([]string{"--profile", "full", "rm", "--force", "--stop"}, fullServices...)...)
		_, _ = compose(ctx, append([]string{"stop"}, baseServices...)...)
	})

	t.Run("nada corría", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
		defer cancel()
		cmd, out := smokeCmd(ctx)
		if err := cmd.Run(); err != nil {
			t.Fatalf("smoke.sh falló: %v\n%s", err, tail(out.String(), 40))
		}
		if !strings.Contains(out.String(), "smoke: todo bien") {
			t.Errorf("smoke.sh terminó sin \"todo bien\":\n%s", tail(out.String(), 20))
		}
		ctrs, running := leftovers(t)
		if len(ctrs) > 0 || len(running) > 0 {
			t.Errorf("después de smoke.sh quedaron contenedores %v y servicios corriendo %v", ctrs, running)
		}
	})

	t.Run("db ya corría para desarrollo", func(t *testing.T) {
		mustCompose(t, "up", "-d", "--wait", "db")
		t.Cleanup(func() { mustCompose(t, "stop", "db") })
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
		defer cancel()
		cmd, out := smokeCmd(ctx)
		if err := cmd.Run(); err != nil {
			t.Fatalf("smoke.sh falló: %v\n%s", err, tail(out.String(), 40))
		}
		ctrs, running := leftovers(t)
		if len(ctrs) > 0 {
			t.Errorf("después de smoke.sh quedaron los contenedores %v", ctrs)
		}
		if strings.Join(running, " ") != "db" {
			t.Errorf("después de smoke.sh corren %v; debía seguir solo db, que ya corría", running)
		}
	})

	t.Run("cortado con SIGTERM", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
		defer cancel()
		cmd, out := smokeCmd(ctx)
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		// Wait until the processes are up, then interrupt.
		deadline := time.Now().Add(4 * time.Minute)
		for {
			if id := strings.TrimSpace(mustCompose(t, "--profile", "full", "ps", "--status", "running", "-q", "api")); id != "" {
				break
			}
			select {
			case err := <-done:
				t.Fatalf("smoke.sh terminó antes de poder cortarlo: %v\n%s", err, tail(out.String(), 20))
			default:
			}
			if time.Now().After(deadline) {
				t.Fatalf("la api no arrancó en 4 min:\n%s", tail(out.String(), 20))
			}
			time.Sleep(200 * time.Millisecond)
		}
		if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
			t.Fatal(err)
		}
		var exit *exec.ExitError
		select {
		case err := <-done:
			if !errors.As(err, &exit) || exit.ExitCode() != 143 {
				t.Errorf("smoke.sh con SIGTERM terminó con %v; se esperaba código 143", err)
			}
		case <-time.After(3 * time.Minute):
			t.Fatalf("smoke.sh no terminó 3 min después del SIGTERM:\n%s", tail(out.String(), 20))
		}
		ctrs, running := leftovers(t)
		if len(ctrs) > 0 || len(running) > 0 {
			t.Errorf("tras cortar smoke.sh quedaron contenedores %v y servicios corriendo %v\n%s", ctrs, running, tail(out.String(), 10))
		}
	})
}
