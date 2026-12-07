package adversarial_test

import (
	"context"
	"encoding/json"
	"net/url"
	"os/exec"
	"slices"
	"testing"
	"time"
)

type composeConfig struct {
	Services map[string]struct {
		Profiles    []string          `json:"profiles"`
		Environment map[string]string `json:"environment"`
		Ports       []struct {
			HostIP    string `json:"host_ip"`
			Published string `json:"published"`
		} `json:"ports"`
	} `json:"services"`
}

func needComposeCLI(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("docker"); err != nil {
		t.Skip("docker no está instalado")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if out, err := compose(ctx, "version"); err != nil {
		t.Skipf("docker compose no está disponible: %v %s", err, out)
	}
}

func composeServices(t *testing.T, args ...string) []string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	out, err := compose(ctx, append(args, "config", "--services")...)
	if err != nil {
		t.Fatalf("docker compose %v config --services: %v\n%s", args, err, out)
	}
	return lines(out)
}

// docker-compose.yml: "docker compose up -d" de desarrollo levanta solo db
// y mailpit; "El perfil full corre además todos los procesos". Y: "Los
// puertos se publican solo en 127.0.0.1: las credenciales son de prueba".
// Restricción global: la app se conecta con un rol que no es superusuario
// (app_login); solo migrate recibe la URL del dueño del esquema.
// No arranca nada: solo lee la configuración que resuelve docker compose.
func TestAdv_ComposeConfig_ProfilesPortsAndRoles(t *testing.T) {
	t.Parallel()
	needComposeCLI(t)

	if got, want := composeServices(t), []string{"db", "mailpit"}; !slices.Equal(got, want) {
		t.Errorf("servicios sin perfil = %v, want %v: `docker compose up` de desarrollo levantaría procesos", got, want)
	}
	full := composeServices(t, "--profile", "full")
	if want := []string{"api", "app", "db", "landing", "mailpit", "migrate", "receptor", "workers"}; !slices.Equal(full, want) {
		t.Errorf("servicios del perfil full = %v, want %v", full, want)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	out, err := compose(ctx, "--profile", "full", "config", "--format", "json")
	if err != nil {
		t.Fatalf("docker compose config --format json: %v\n%s", err, out)
	}
	var cfg composeConfig
	if err := json.Unmarshal([]byte(out), &cfg); err != nil {
		t.Fatalf("config json: %v", err)
	}
	for name, svc := range cfg.Services {
		for _, p := range svc.Ports {
			if p.HostIP != "127.0.0.1" {
				t.Errorf("%s publica el puerto %s en %q, no solo en 127.0.0.1", name, p.Published, p.HostIP)
			}
		}
	}
	for _, name := range []string{"api", "receptor", "workers"} {
		env := cfg.Services[name].Environment
		u, err := url.Parse(env["DATABASE_URL"])
		if err != nil || u.User.Username() != "app_login" {
			t.Errorf("%s: DATABASE_URL = %q, debe conectarse como app_login (sin superusuario ni BYPASSRLS)", name, env["DATABASE_URL"])
		}
		if v, ok := env["MIGRATIONS_DATABASE_URL"]; ok {
			t.Errorf("%s recibe MIGRATIONS_DATABASE_URL (%q): la URL del superusuario es solo para migrate", name, v)
		}
	}
	if _, ok := cfg.Services["migrate"].Environment["MIGRATIONS_DATABASE_URL"]; !ok {
		t.Errorf("migrate no recibe MIGRATIONS_DATABASE_URL")
	}
}
