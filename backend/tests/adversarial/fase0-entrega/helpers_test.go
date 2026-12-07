// Package adversarial_test holds the adversarial tests of the Hito D
// (feature/fase0-entrega): they try to break the container images, the full
// compose profile, the nginx front of the app, the startup and shutdown of
// the processes, and the CI workflow.
//
// The tests that only need the binaries or the repository files run in
// every go test. The ones that drive the full compose profile run only with
// WACRM_ADVERSARIAL_COMPOSE=1 (make adversarial-entrega): they need Docker
// and the ports 5432, 1025, 8025, 8080, 8081, 8082 and 8088 free, and when
// the package finishes they remove the full-profile containers they started
// and stop db and mailpit (the data volume is kept).
package adversarial_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

const (
	composeEnvVar = "WACRM_ADVERSARIAL_COMPOSE"

	apiURL      = "http://localhost:8080"
	receptorURL = "http://localhost:8081"
	workersURL  = "http://localhost:8082"
	appURL      = "http://localhost:8088"
	// appOrigin is PUBLIC_ORIGIN of the full profile.
	appOrigin = "http://localhost:8088"
	// ownerDBURL is the schema owner of the compose database (superuser).
	ownerDBURL = "postgres://wacrm:wacrm@localhost:5432/wacrm?sslmode=disable" //nolint:gosec // G101: local test credentials of docker-compose.yml.

	backendImage = "wacrm-backend:local"
	appImage     = "wacrm-app:local"

	goodPass = "ñandú2026"
)

var (
	fullServices = []string{"migrate", "api", "receptor", "workers", "app", "landing"}
	baseServices = []string{"db", "mailpit"}
	stackPorts   = []int{5432, 1025, 8025, 8080, 8081, 8082, 8088, 8089}
)

// paths of the repository, from this package's directory.
var (
	repoRoot    string
	backendRoot string
)

func init() {
	wd, err := os.Getwd()
	if err != nil {
		panic(err)
	}
	backendRoot = filepath.Clean(filepath.Join(wd, "..", "..", ".."))
	repoRoot = filepath.Dir(backendRoot)
}

func TestMain(m *testing.M) {
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-sig
		fmt.Fprintln(os.Stderr, "adversarial: interrumpido; limpiando lo que se levantó")
		stack.teardown()
		bins.remove()
		os.Exit(130)
	}()
	code := m.Run()
	signal.Stop(sig)
	stack.teardown()
	bins.remove()
	os.Exit(code)
}

// command runs name with args in dir. COMPOSE_PROFILES is dropped from the
// environment so `docker compose` without --profile means no profile.
func command(ctx context.Context, dir, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...) //nolint:gosec // G204: test helper; the arguments are fixed by the tests.
	cmd.Dir = dir
	cmd.Env = slices.DeleteFunc(os.Environ(), func(kv string) bool {
		return strings.HasPrefix(kv, "COMPOSE_PROFILES=")
	})
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func docker(ctx context.Context, args ...string) (string, error) {
	return command(ctx, repoRoot, "docker", args...)
}

func compose(ctx context.Context, args ...string) (string, error) {
	return docker(ctx, append([]string{"compose"}, args...)...)
}

func mustCompose(t *testing.T, args ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	out, err := compose(ctx, args...)
	if err != nil {
		t.Fatalf("docker compose %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return out
}

func mustDocker(t *testing.T, args ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	out, err := docker(ctx, args...)
	if err != nil {
		t.Fatalf("docker %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return out
}

func lines(s string) []string {
	var out []string
	for l := range strings.SplitSeq(s, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	slices.Sort(out)
	return out
}

func portBusy(port int) bool {
	c, err := net.DialTimeout("tcp", "127.0.0.1:"+strconv.Itoa(port), 500*time.Millisecond)
	if err != nil {
		return false
	}
	_ = c.Close()
	return true
}

// --- The compose stack (full profile) ---

type stackState struct {
	once sync.Once
	mu   sync.Mutex
	// started: this package started the stack, so teardown removes it.
	started bool
	skip    string
	err     error
	// noProfileRunning: services running after a plain `docker compose up`.
	noProfileRunning []string
}

var stack stackState

// needStack skips unless WACRM_ADVERSARIAL_COMPOSE=1, starts the full
// profile once per package run and waits until every process answers.
func needStack(t *testing.T) {
	t.Helper()
	if os.Getenv(composeEnvVar) != "1" {
		t.Skipf("requiere %s=1 (make adversarial-entrega): levanta el perfil full de docker compose", composeEnvVar)
	}
	stack.once.Do(stack.start)
	if stack.skip != "" {
		t.Skip(stack.skip)
	}
	if stack.err != nil {
		t.Fatal(stack.err)
	}
	waitStackReady(t)
}

func (s *stackState) start() {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	if out, err := docker(ctx, "info"); err != nil {
		s.skip = "Docker no responde: " + strings.TrimSpace(out)
		return
	}
	for _, p := range stackPorts {
		if portBusy(p) {
			s.skip = fmt.Sprintf("el puerto %d está ocupado (quizá db/mailpit de desarrollo u otra copia del proyecto): "+
				"estas pruebas necesitan libres %v", p, stackPorts)
			return
		}
	}
	s.mu.Lock()
	s.started = true
	s.mu.Unlock()

	// 1. `docker compose up` without a profile, as a developer runs it.
	if out, err := compose(ctx, "up", "-d", "--wait"); err != nil {
		s.err = fmt.Errorf("docker compose up -d --wait: %v\n%s", err, out)
		return
	}
	out, err := compose(ctx, "--profile", "full", "ps", "--status", "running", "--services")
	if err != nil {
		s.err = fmt.Errorf("docker compose ps: %v\n%s", err, out)
		return
	}
	s.noProfileRunning = lines(out)

	// 2. The full profile, built from this worktree.
	if out, err := compose(ctx, "--profile", "full", "up", "-d", "--build"); err != nil {
		s.err = fmt.Errorf("docker compose --profile full up -d --build: %v\n%s", err, out)
		return
	}
	deadline := time.Now().Add(3 * time.Minute)
	for {
		out, _ := compose(ctx, "--profile", "full", "ps", "-a", "--format", "{{.State}} {{.ExitCode}}", "migrate")
		f := strings.Fields(out)
		if len(f) == 2 && f[0] == "exited" {
			if f[1] != "0" {
				logs, _ := compose(ctx, "--profile", "full", "logs", "--no-color", "migrate")
				s.err = fmt.Errorf("migrate terminó con código %s:\n%s", f[1], logs)
				return
			}
			break
		}
		if time.Now().After(deadline) {
			s.err = fmt.Errorf("migrate no terminó en 3 min (estado %q)", out)
			return
		}
		time.Sleep(time.Second)
	}
}

func (s *stackState) teardown() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.started {
		return
	}
	s.started = false
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	fmt.Fprintf(os.Stderr, "adversarial: borrando %v y deteniendo %v\n", fullServices, baseServices)
	if out, err := compose(ctx, append([]string{"--profile", "full", "rm", "--force", "--stop"}, fullServices...)...); err != nil {
		fmt.Fprintf(os.Stderr, "adversarial: docker compose rm: %v\n%s\n", err, out)
	}
	if out, err := compose(ctx, append([]string{"stop"}, baseServices...)...); err != nil {
		fmt.Fprintf(os.Stderr, "adversarial: docker compose stop: %v\n%s\n", err, out)
	}
}

// waitStackReady waits until api, receptor and workers answer /healthz and
// the app answers / (each test leaves them running).
func waitStackReady(t *testing.T) {
	t.Helper()
	waitHealthz(t, apiURL, receptorURL, workersURL)
	waitStatus(t, appURL+"/", http.StatusOK, 60*time.Second)
}

func waitHealthz(t *testing.T, bases ...string) {
	t.Helper()
	for _, b := range bases {
		waitStatus(t, b+"/healthz", http.StatusOK, 60*time.Second)
	}
}

func waitStatus(t *testing.T, url string, want int, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	last := ""
	for {
		st, _, body, err := get(url, nil)
		if err == nil && st == want {
			return
		}
		last = fmt.Sprintf("%d %v %.200s", st, err, body)
		if time.Now().After(deadline) {
			t.Fatalf("GET %s no respondió %d en %v; último: %s", url, want, timeout, last)
		}
		time.Sleep(500 * time.Millisecond)
	}
}

// container is the state of a service's container.
type container struct {
	ID           string
	StartedAt    string
	RestartCount int
	Running      bool
	Status       string
	ExitCode     int
	IP           string
	Network      string
}

func inspectService(t *testing.T, svc string) container {
	t.Helper()
	id := strings.TrimSpace(mustCompose(t, "--profile", "full", "ps", "-a", "-q", svc))
	if id == "" || strings.Contains(id, "\n") {
		t.Fatalf("contenedor de %s: %q", svc, id)
	}
	return inspectContainer(t, id)
}

func inspectContainer(t *testing.T, id string) container {
	t.Helper()
	out := mustDocker(t, "inspect", "-f",
		`{{.Id}}|{{.State.StartedAt}}|{{.RestartCount}}|{{.State.Running}}|{{.State.Status}}|{{.State.ExitCode}}|`+
			`{{range $k, $v := .NetworkSettings.Networks}}{{$k}}={{$v.IPAddress}}{{end}}`, id)
	f := strings.Split(strings.TrimSpace(out), "|")
	if len(f) != 7 {
		t.Fatalf("docker inspect %s: %q", id, out)
	}
	rc, _ := strconv.Atoi(f[2])
	ec, _ := strconv.Atoi(f[5])
	c := container{ID: f[0], StartedAt: f[1], RestartCount: rc, Running: f[3] == "true", Status: f[4], ExitCode: ec}
	if n, ip, ok := strings.Cut(f[6], "="); ok {
		c.Network, c.IP = n, ip
	}
	return c
}

// --- HTTP ---

var httpClient = &http.Client{
	Timeout: 20 * time.Second,
	// The tests look at redirects themselves.
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func get(url string, cookie *http.Cookie) (int, http.Header, string, error) {
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil)
	if err != nil {
		return 0, nil, "", err
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	return do(req)
}

func do(req *http.Request) (int, http.Header, string, error) {
	resp, err := httpClient.Do(req)
	if err != nil {
		return 0, nil, "", err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	return resp.StatusCode, resp.Header, string(body), err
}

// postJSON posts body to base+path as the app would: Origin = PUBLIC_ORIGIN.
func postJSON(base, path string, body io.Reader, size int64) (int, http.Header, string, error) {
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, base+path, body)
	if err != nil {
		return 0, nil, "", err
	}
	req.ContentLength = size
	req.Header.Set("Origin", appOrigin)
	req.Header.Set("Content-Type", "application/json")
	return do(req)
}

func errCode(body string) string {
	var e struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	_ = json.Unmarshal([]byte(body), &e)
	return e.Error.Code
}

func uniqueEmail(tag string) string {
	return fmt.Sprintf("adv-entrega-%s-%d@mail.pe", tag, time.Now().UnixNano())
}

// signup registers a new business through base and returns its session
// cookie, or the status and body when it did not answer 201.
func signup(base, email string) (*http.Cookie, int, string, error) {
	b, _ := json.Marshal(map[string]string{
		"business_name": "Bodega Adversarial",
		"business_type": "bodega",
		"owner_name":    "Ana Torres",
		"email":         email,
		"password":      goodPass,
	})
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, base+"/api/auth/signup", bytes.NewReader(b))
	if err != nil {
		return nil, 0, "", err
	}
	req.Header.Set("Origin", appOrigin)
	req.Header.Set("Content-Type", "application/json")
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, 0, "", err
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusCreated {
		return nil, resp.StatusCode, string(body), nil
	}
	for _, c := range resp.Cookies() {
		if c.Name == "wacrm_session" {
			return c, resp.StatusCode, string(body), nil
		}
	}
	return nil, resp.StatusCode, string(body), fmt.Errorf("201 sin cookie wacrm_session")
}

func mustSignup(t *testing.T, base, email string) *http.Cookie {
	t.Helper()
	c, st, body, err := signup(base, email)
	if err != nil || c == nil {
		t.Fatalf("registro %s en %s: %d %v %.300s", email, base, st, err, body)
	}
	return c
}

// rawGET sends path exactly as written (no client-side cleaning) and reads
// the response.
func rawGET(t *testing.T, hostport, path string) (int, http.Header, string) {
	t.Helper()
	conn, err := net.DialTimeout("tcp", hostport, 5*time.Second)
	if err != nil {
		t.Fatalf("conectar a %s: %v", hostport, err)
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	if _, err := fmt.Fprintf(conn, "GET %s HTTP/1.1\r\nHost: localhost:8088\r\nConnection: close\r\n\r\n", path); err != nil {
		t.Fatalf("escribir la petición %q: %v", path, err)
	}
	resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatalf("leer la respuesta a %q: %v", path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return resp.StatusCode, resp.Header, string(body)
}
