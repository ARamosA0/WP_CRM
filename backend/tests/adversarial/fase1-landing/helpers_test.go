// Package adversarial_test holds the adversarial tests of story 3 of Phase 1
// (feature/fase1-landing): the public catalog of plans (catalog/plans.json
// and migration 00013), what the application role can do to it, and the
// nginx container of the landing.
//
// The static tests run in every go test; the database tests need Docker and
// are skipped under -short. The container tests run only with
// WACRM_ADVERSARIAL_COMPOSE=1: they build the image of the compose service
// landing and run it on a free port of 127.0.0.1 (not 8089), and remove the
// container when the package ends.
package adversarial_test

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

const composeEnvVar = "WACRM_ADVERSARIAL_COMPOSE"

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
	code := m.Run()
	landing.stop()
	os.Exit(code)
}

func readRepoFile(t *testing.T, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(repoRoot, rel)) //nolint:gosec // G304: fixed paths of the repository.
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// --- The catalog ---

type jsonPlan struct {
	Code           string   `json:"code"`
	Name           string   `json:"name"`
	MonthlyPrice   int      `json:"monthly_price"`
	IncludedUsers  int      `json:"included_users"`
	ExtraUserPrice int      `json:"extra_user_price"`
	Adds           []string `json:"adds"`
}

type jsonCatalog struct {
	Currency string     `json:"currency"`
	Plans    []jsonPlan `json:"plans"`
}

func readCatalog(t *testing.T) jsonCatalog {
	t.Helper()
	dec := json.NewDecoder(strings.NewReader(readRepoFile(t, "catalog/plans.json")))
	dec.DisallowUnknownFields()
	var c jsonCatalog
	if err := dec.Decode(&c); err != nil {
		t.Fatalf("catalog/plans.json: %v", err)
	}
	return c
}

// sqlPlan is a row of the INSERT of migration 00013, read from the file
// (no database).
type sqlPlan struct {
	jsonPlan
	Position int
}

var (
	rowRE   = regexp.MustCompile(`\(\s*'((?:[^']|'')*)',\s*'((?:[^']|'')*)',\s*(-?\d+),\s*(-?\d+),\s*(-?\d+),\s*ARRAY\[(.*?)\],\s*(-?\d+)\s*\)`)
	itemRE  = regexp.MustCompile(`'((?:[^']|'')*)'`)
	upDownR = regexp.MustCompile(`(?s)-- \+goose Up(.*)-- \+goose Down(.*)`)
)

func readMigrationPlans(t *testing.T) []sqlPlan {
	t.Helper()
	sql := readRepoFile(t, "backend/migrations/00013_billing_plans.sql")
	m := upDownR.FindStringSubmatch(sql)
	if m == nil {
		t.Fatal("00013_billing_plans.sql sin -- +goose Up / Down")
	}
	var out []sqlPlan
	for _, r := range rowRE.FindAllStringSubmatch(m[1], -1) {
		var p sqlPlan
		p.Code = strings.ReplaceAll(r[1], "''", "'")
		p.Name = strings.ReplaceAll(r[2], "''", "'")
		_, _ = fmt.Sscan(r[3], &p.MonthlyPrice)
		_, _ = fmt.Sscan(r[4], &p.IncludedUsers)
		_, _ = fmt.Sscan(r[5], &p.ExtraUserPrice)
		for _, it := range itemRE.FindAllStringSubmatch(r[6], -1) {
			p.Adds = append(p.Adds, strings.ReplaceAll(it[1], "''", "'"))
		}
		_, _ = fmt.Sscan(r[7], &p.Position)
		out = append(out, p)
	}
	return out
}

func readDir(t *testing.T, rel string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(repoRoot, rel))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

// --- The landing container ---

type landingState struct {
	once sync.Once
	skip string
	err  error
	id   string
	addr string // 127.0.0.1:port
}

var landing landingState

func command(ctx context.Context, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...) //nolint:gosec // G204: test helper; the arguments are fixed by the tests.
	cmd.Dir = repoRoot
	cmd.Env = slices.DeleteFunc(os.Environ(), func(kv string) bool { return strings.HasPrefix(kv, "COMPOSE_PROFILES=") })
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// needLanding skips unless WACRM_ADVERSARIAL_COMPOSE=1; it builds the image
// of the compose service landing once and runs it on a free local port.
func needLanding(t *testing.T) string {
	t.Helper()
	if os.Getenv(composeEnvVar) != "1" {
		t.Skipf("requiere %s=1: construye y corre la imagen de la landing", composeEnvVar)
	}
	landing.once.Do(landing.start)
	if landing.skip != "" {
		t.Skip(landing.skip)
	}
	if landing.err != nil {
		t.Fatal(landing.err)
	}
	return landing.addr
}

func (s *landingState) start() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	if out, err := command(ctx, "docker", "info"); err != nil {
		s.skip = "Docker no responde: " + strings.TrimSpace(out)
		return
	}
	if out, err := command(ctx, "docker", "compose", "--profile", "full", "build", "landing"); err != nil {
		s.err = fmt.Errorf("docker compose build landing: %w\n%s", err, out)
		return
	}
	out, err := command(ctx, "docker", "run", "-d", "--rm", "-p", "127.0.0.1::80", "wacrm-landing:local")
	if err != nil {
		s.err = fmt.Errorf("docker run: %w\n%s", err, out)
		return
	}
	s.id = strings.TrimSpace(out)
	port, err := command(ctx, "docker", "port", s.id, "80/tcp")
	if err != nil {
		s.err = fmt.Errorf("docker port: %w\n%s", err, port)
		return
	}
	s.addr = strings.TrimSpace(strings.Split(strings.TrimSpace(port), "\n")[0])
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		if c, err := net.DialTimeout("tcp", s.addr, time.Second); err == nil {
			_ = c.Close()
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	s.err = fmt.Errorf("la landing no abrió %s", s.addr)
}

func (s *landingState) stop() {
	if s.id == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	_, _ = command(ctx, "docker", "rm", "-f", s.id)
}

// raw sends one request exactly as written (no client-side cleaning of the
// path) and reads the response.
func raw(t *testing.T, addr, method, path string, extra ...string) (int, http.Header, string) {
	t.Helper()
	conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		t.Fatalf("conectar a %s: %v", addr, err)
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	req := fmt.Sprintf("%s %s HTTP/1.1\r\nHost: %s\r\nConnection: close\r\n", method, path, addr)
	for _, h := range extra {
		req += h + "\r\n"
	}
	if _, err := io.WriteString(conn, req+"\r\n"); err != nil {
		t.Fatalf("escribir %s %q: %v", method, path, err)
	}
	resp, err := http.ReadResponse(bufio.NewReader(conn), &http.Request{Method: method})
	if err != nil {
		t.Fatalf("leer la respuesta a %s %q: %v", method, path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return resp.StatusCode, resp.Header, string(body)
}
