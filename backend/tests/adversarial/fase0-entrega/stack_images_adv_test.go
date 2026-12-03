package adversarial_test

import (
	"archive/tar"
	"context"
	"errors"
	"io"
	"net/http"
	"os/exec"
	"path"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// imageFiles lists the files of image, read from `docker export` of a
// container created (not started) from it.
func imageFiles(t *testing.T, image string) []*tar.Header {
	t.Helper()
	id := strings.TrimSpace(mustDocker(t, "create", image, "/no-existe"))
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		_, _ = docker(ctx, "rm", "-f", id)
	})
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "docker", "export", id) //nolint:gosec // G204: id comes from docker create.
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	var out []*tar.Header
	tr := tar.NewReader(stdout)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatalf("leer docker export de %s: %v", image, err)
		}
		out = append(out, h)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatalf("docker export %s: %v", image, err)
	}
	return out
}

// processUIDs returns the uid of every process of container id.
func processUIDs(t *testing.T, id string) []string {
	t.Helper()
	out := mustDocker(t, "top", id, "-eo", "pid,uid")
	var uids []string
	for _, l := range strings.Split(strings.TrimSpace(out), "\n")[1:] {
		if f := strings.Fields(l); len(f) == 2 {
			uids = append(uids, f[1])
		}
	}
	if len(uids) == 0 {
		t.Fatalf("docker top %s no listó procesos:\n%s", id, out)
	}
	return uids
}

var shells = []string{"sh", "bash", "ash", "dash", "zsh", "ksh", "busybox"}

func isEnvFile(name string) bool {
	base := path.Base(name)
	return base == ".env" || strings.HasPrefix(base, ".env.")
}

// Tarea 23 (ataque pedido): `docker compose up` sin perfil no levanta los
// procesos. docker-compose.yml: "docker compose up -d" de desarrollo
// levanta db y mailpit; los procesos van en el perfil full.
func TestAdvCompose_UpWithoutProfile_StartsOnlyDbAndMailpit(t *testing.T) {
	needStack(t)
	if want := []string{"db", "mailpit"}; !slices.Equal(stack.noProfileRunning, want) {
		t.Errorf("tras `docker compose up -d --wait` corrían %v, want %v", stack.noProfileRunning, want)
	}
}

// backend/Dockerfile: "la imagen final no trae shell" y `USER
// nonroot:nonroot`; plan, Tarea 21: "imagen final distroless con /app/api,
// /app/receptor, /app/workers y /app/migrate"; backend/.dockerignore: "sin
// pruebas ni artefactos locales" (.env incluido).
func TestAdvCompose_BackendImage_NonRootNoShellNoTestsNoEnv(t *testing.T) {
	needStack(t)

	user := strings.TrimSpace(mustDocker(t, "image", "inspect", "-f", "{{.Config.User}}", backendImage))
	if u, _, _ := strings.Cut(user, ":"); u == "" || u == "root" || u == "0" {
		t.Errorf("la imagen %s corre como %q (root)", backendImage, user)
	}
	for _, svc := range []string{"api", "receptor", "workers"} {
		c := inspectService(t, svc)
		for _, uid := range processUIDs(t, c.ID) {
			if uid == "0" {
				t.Errorf("%s: un proceso corre con uid 0", svc)
			}
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	for _, sh := range []string{"/bin/sh", "/busybox/sh", "/usr/bin/env"} {
		out, err := docker(ctx, "run", "--rm", "--entrypoint", sh, backendImage, "-c", "echo pwned")
		if err == nil || strings.Contains(out, "pwned") {
			t.Errorf("la imagen ejecutó %s: err=%v out=%q", sh, err, out)
		}
	}

	var app []string
	for _, h := range imageFiles(t, backendImage) {
		name := strings.TrimSuffix(h.Name, "/")
		base := path.Base(name)
		switch {
		case h.Typeflag != tar.TypeDir && slices.Contains(shells, base):
			t.Errorf("la imagen trae un shell: /%s", name)
		case isEnvFile(name):
			t.Errorf("la imagen trae un archivo de entorno: /%s", name)
		case strings.HasSuffix(name, ".go") || base == "go.mod" || base == "go.sum":
			t.Errorf("la imagen trae código fuente: /%s", name)
		case base == "tests" || base == "testdata" || strings.HasSuffix(base, ".test"):
			t.Errorf("la imagen trae pruebas: /%s", name)
		}
		if dir, file := path.Split(name); dir == "app/" && h.Typeflag != tar.TypeDir {
			app = append(app, file)
			if h.Uid != 0 || h.Mode&0o022 != 0 {
				t.Logf("OBSERVACIÓN: /%s es del uid %d con modo %o: el usuario nonroot podría reescribirlo", name, h.Uid, h.Mode)
			}
		}
	}
	slices.Sort(app)
	if want := []string{"api", "migrate", "receptor", "workers"}; !slices.Equal(app, want) {
		t.Errorf("/app contiene %v, want %v", app, want)
	}
}

// frontend/.dockerignore: "nada local entra" y excluye app/e2e y app/tests;
// frontend/app/Dockerfile: nginx sirve el build de Vite. Lo servido
// (/usr/share/nginx/html) no debe traer pruebas, .env, mapas de código
// fuente ni la configuración. El usuario y el shell de esta imagen no están
// especificados en ningún documento: solo se reportan.
func TestAdvCompose_AppImage_ServesOnlyTheBuild(t *testing.T) {
	needStack(t)
	const root = "usr/share/nginx/html/"
	var served []string
	hasShell := false
	for _, h := range imageFiles(t, appImage) {
		name := strings.TrimSuffix(h.Name, "/")
		if slices.Contains([]string{"bin/sh", "bin/ash", "bin/busybox"}, name) {
			hasShell = true
		}
		rel, ok := strings.CutPrefix(name, root)
		if !ok || h.Typeflag == tar.TypeDir {
			continue
		}
		served = append(served, rel)
		base := path.Base(rel)
		switch {
		case isEnvFile(rel):
			t.Errorf("nginx sirve un archivo de entorno: /%s", rel)
		case strings.HasSuffix(rel, ".map"):
			t.Errorf("nginx sirve un mapa de código fuente: /%s", rel)
		case strings.Contains(rel, "e2e/") || strings.Contains(rel, "tests/") || strings.Contains(base, ".test.") || strings.Contains(base, ".spec."):
			t.Errorf("nginx sirve pruebas: /%s", rel)
		case slices.Contains([]string{"nginx.conf", "Dockerfile", "package.json", "package-lock.json", "vite.config.ts", "playwright.config.ts", "tsconfig.json"}, base),
			strings.HasSuffix(rel, ".ts") || strings.HasSuffix(rel, ".tsx"):
			t.Errorf("nginx sirve un archivo del repositorio: /%s", rel)
		}
	}
	if !slices.Contains(served, "index.html") {
		t.Errorf("nginx no sirve index.html: %v", served)
	}
	t.Logf("archivos servidos: %v", served)

	user := strings.TrimSpace(mustDocker(t, "image", "inspect", "-f", "{{.Config.User}}", appImage))
	uids := processUIDs(t, inspectService(t, "app").ID)
	if user == "" || slices.Contains(uids, "0") {
		t.Logf("DUDOSO: la imagen de la app no fija USER (Config.User=%q); uids de sus procesos: %v (el maestro de nginx corre como root)", user, uids)
	}
	if hasShell {
		t.Logf("DUDOSO: la imagen de la app (nginx:alpine) trae shell (/bin/sh); solo la del backend promete no traerlo")
	}
}

// Restricción global del plan: "La app se conecta con un rol que no es
// superusuario y no tiene BYPASSRLS". Se mira en pg_stat_activity con qué
// rol se conectan de verdad la api y workers del perfil full.
func TestAdvCompose_ProcessesConnectAsTheAppRole(t *testing.T) {
	needStack(t)
	// Una cookie inventada obliga a la api a consultar la base.
	fake := &http.Cookie{Name: "wacrm_session", Value: "inventada"} //nolint:gosec // G124: a request cookie; the attributes do not apply.
	if st, _, body, err := get(appURL+"/api/auth/me", fake); err != nil || st != http.StatusUnauthorized {
		t.Fatalf("GET /api/auth/me con cookie inventada = %d %v %s", st, err, body)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	conn, err := pgx.Connect(ctx, ownerDBURL)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(context.Background()) }()
	for _, svc := range []string{"api", "workers"} {
		ip := inspectService(t, svc).IP
		rows, err := conn.Query(ctx, `
			select a.usename, r.rolsuper, r.rolbypassrls
			from pg_stat_activity a join pg_roles r on r.rolname = a.usename
			where a.client_addr = $1::inet`, ip)
		if err != nil {
			t.Fatal(err)
		}
		type role struct {
			name          string
			super, bypass bool
		}
		roles, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (role, error) {
			var x role
			err := r.Scan(&x.name, &x.super, &x.bypass)
			return x, err
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(roles) == 0 {
			t.Logf("%s (%s) no tiene conexiones abiertas ahora", svc, ip)
		}
		for _, r := range roles {
			if r.name != "app_login" || r.super || r.bypass {
				t.Errorf("%s se conecta como %s (superusuario=%v, bypassrls=%v)", svc, r.name, r.super, r.bypass)
			}
		}
	}
}
