package adversarial_test

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// binaries holds the four binaries, built once per package run.
type binaries struct {
	once sync.Once
	dir  string
	err  error
}

var bins binaries

// remove deletes the binaries (TestMain calls it at the end).
func (b *binaries) remove() {
	if b.dir != "" {
		_ = os.RemoveAll(b.dir)
	}
}

func binary(t *testing.T, name string) string {
	t.Helper()
	bins.once.Do(func() {
		dir, err := os.MkdirTemp("", "wacrm-adv-entrega-bin-")
		if err != nil {
			bins.err = err
			return
		}
		bins.dir = dir
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		out, err := command(ctx, backendRoot, "go", "build", "-o", dir+string(os.PathSeparator),
			"./cmd/api", "./cmd/receptor", "./cmd/workers", "./cmd/migrate")
		if err != nil {
			bins.err = errors.New("go build: " + err.Error() + "\n" + out)
		}
	})
	if bins.err != nil {
		t.Fatal(bins.err)
	}
	return filepath.Join(bins.dir, name)
}

// runBinary runs bin with exactly env (nothing inherited) and returns its
// combined output and exit code. A process still running after 15 s
// started despite the configuration: that is reported as such.
func runBinary(t *testing.T, bin string, env map[string]string) (string, int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin) //nolint:gosec // G204: the binaries were just built by the test.
	cmd.Dir = t.TempDir()
	cmd.Env = []string{}
	for k, v := range env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	out, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		t.Fatalf("%s siguió corriendo 15 s con env %v: arrancó en vez de fallar\n%s", filepath.Base(bin), env, out)
	}
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatalf("ejecutar %s: %v", bin, err)
	}
	return string(out), cmd.ProcessState.ExitCode()
}

// errorLine returns the "error" field of the last JSON log line at level
// ERROR in out, or "" when there is none.
func errorLine(out string) string {
	var last string
	for l := range strings.SplitSeq(out, "\n") {
		var rec struct {
			Level string `json:"level"`
			Msg   string `json:"msg"`
			Error string `json:"error"`
		}
		if json.Unmarshal([]byte(l), &rec) == nil && rec.Level == "ERROR" {
			last = rec.Msg + ": " + rec.Error
		}
	}
	return last
}

// validEnv is a configuration that config.Load accepts. The database
// refuses connections at once, so a process that got past the
// configuration fails quickly instead of hanging. The listen addresses use
// random ports so nothing collides.
func validEnv() map[string]string {
	return map[string]string{ //nolint:gosec // G101: fake credentials of an unreachable database.
		"DATABASE_URL":  "postgres://app_login:s3cr3t-adv@127.0.0.1:1/wacrm?sslmode=disable&connect_timeout=2",
		"PUBLIC_ORIGIN": "http://localhost:8088",
		"HTTP_ADDR":     "127.0.0.1:0",
		"RECEPTOR_ADDR": "127.0.0.1:0",
		"WORKERS_ADDR":  "127.0.0.1:0",
	}
}

func with(base map[string]string, kv ...string) map[string]string {
	m := maps.Clone(base)
	for i := 0; i+1 < len(kv); i += 2 {
		if kv[i+1] == "<unset>" {
			delete(m, kv[i])
			continue
		}
		m[kv[i]] = kv[i+1]
	}
	return m
}

// Tarea 23, ataque mínimo: "Variables de entorno faltantes (los procesos
// fallan al arrancar con un mensaje claro)". Y config.Load: "DATABASE_URL
// and PUBLIC_ORIGIN are required. Every problem found is reported in the
// returned error, each one naming its variable". Cada proceso largo (api,
// receptor, workers) debe terminar con código ≠ 0 y un log de error que
// nombre la variable, sin llegar a escuchar ni a conectarse.
func TestAdv_Binaries_MissingOrInvalidEnv_FailNamingTheVariable(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		env  map[string]string
		want []string
	}{
		{"sin ninguna variable", map[string]string{}, []string{"DATABASE_URL", "PUBLIC_ORIGIN"}},
		{"falta DATABASE_URL", with(validEnv(), "DATABASE_URL", "<unset>"), []string{"DATABASE_URL"}},
		{"DATABASE_URL vacía", with(validEnv(), "DATABASE_URL", ""), []string{"DATABASE_URL"}},
		{"falta PUBLIC_ORIGIN", with(validEnv(), "PUBLIC_ORIGIN", "<unset>"), []string{"PUBLIC_ORIGIN"}},
		{"PUBLIC_ORIGIN con barra final", with(validEnv(), "PUBLIC_ORIGIN", "http://localhost:8088/"), []string{"PUBLIC_ORIGIN"}},
		{"ENV desconocido", with(validEnv(), "ENV", "prod"), []string{"ENV"}},
		{"SESSION_TTL inválido", with(validEnv(), "SESSION_TTL", "30 días"), []string{"SESSION_TTL"}},
		{"COOKIE_SECURE inválido", with(validEnv(), "COOKIE_SECURE", "sí"), []string{"COOKIE_SECURE"}},
		// La última letra es la "а" cirílica (U+0430), que se ve igual.
		{"DEFAULT_TIMEZONE inválida", with(validEnv(), "DEFAULT_TIMEZONE", "America/Limа"), []string{"DEFAULT_TIMEZONE"}},
	}
	for _, bin := range []string{"api", "receptor", "workers"} {
		path := binary(t, bin)
		for _, tc := range cases {
			t.Run(bin+"/"+tc.name, func(t *testing.T) {
				t.Parallel()
				out, code := runBinary(t, path, tc.env)
				if code == 0 {
					t.Fatalf("%s terminó con código 0; debía fallar al arrancar\n%s", bin, out)
				}
				line := errorLine(out)
				if line == "" {
					t.Fatalf("%s no dejó un log de error JSON (level ERROR):\n%s", bin, out)
				}
				for _, v := range tc.want {
					if !strings.Contains(line, v) {
						t.Errorf("%s: el mensaje no nombra %s: %q", bin, v, line)
					}
				}
				if strings.Contains(out, "s3cr3t-adv") {
					t.Logf("DUDOSO: %s escribió la contraseña de DATABASE_URL en el log: %s", bin, out)
				}
			})
		}
	}
}

// cmd/migrate: "run reads only MIGRATIONS_DATABASE_URL". Sin ella debe
// fallar nombrándola, y nunca caer a DATABASE_URL (que es el rol de la app,
// sin permisos de dueño del esquema).
func TestAdv_Migrate_MissingURL_FailsNamingTheVariable(t *testing.T) {
	t.Parallel()
	path := binary(t, "migrate")
	for name, env := range map[string]map[string]string{
		"sin ninguna variable":          {},
		"MIGRATIONS_DATABASE_URL vacía": {"MIGRATIONS_DATABASE_URL": ""},
		"solo DATABASE_URL":             {"DATABASE_URL": "postgres://app_login:s3cr3t-adv@127.0.0.1:1/wacrm?sslmode=disable"}, //nolint:gosec // G101: fake credentials.
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			out, code := runBinary(t, path, env)
			if code == 0 {
				t.Fatalf("migrate terminó con código 0; debía fallar\n%s", out)
			}
			line := errorLine(out)
			if !strings.Contains(line, "MIGRATIONS_DATABASE_URL") {
				t.Errorf("el mensaje no nombra MIGRATIONS_DATABASE_URL: %q\n%s", line, out)
			}
			if strings.Contains(out, "127.0.0.1:1") {
				t.Errorf("migrate intentó conectarse con DATABASE_URL:\n%s", out)
			}
		})
	}
}

// Valores inválidos que config.Load no revisa (el formato de las URL de la
// base, una URL en blanco, una dirección de escucha). Ningún documento pide
// que el mensaje nombre la variable en estos casos, así que solo se
// reporta. Sí se exige lo que dice database.Open: "a wrong URL or an
// unreachable database fails at startup".
func TestAdv_Binaries_InvalidURLsAndAddrs_Dudoso(t *testing.T) {
	t.Parallel()
	type probe struct {
		bin, name string
		env       map[string]string
		mustFail  bool
		varName   string
	}
	probes := []probe{
		{"api", "DATABASE_URL con puerto inválido", with(validEnv(), "DATABASE_URL", "postgres://app_login:s3cr3t-adv@127.0.0.1:notaport/wacrm"), true, "DATABASE_URL"},
		{"workers", "DATABASE_URL de otro motor", with(validEnv(), "DATABASE_URL", "mysql://app_login:s3cr3t-adv@127.0.0.1/wacrm"), true, "DATABASE_URL"},
		{"api", "DATABASE_URL inalcanzable", validEnv(), true, "DATABASE_URL"},
		{"api", "DATABASE_URL en blanco", with(validEnv(), "DATABASE_URL", "   "), false, "DATABASE_URL"},
		{"migrate", "MIGRATIONS_DATABASE_URL con puerto inválido", map[string]string{"MIGRATIONS_DATABASE_URL": "postgres://wacrm:s3cr3t-adv@127.0.0.1:notaport/wacrm"}, true, "MIGRATIONS_DATABASE_URL"},
		{"migrate", "MIGRATIONS_DATABASE_URL en blanco", map[string]string{"MIGRATIONS_DATABASE_URL": "   "}, false, "MIGRATIONS_DATABASE_URL"},
		{"receptor", "RECEPTOR_ADDR sin puerto", with(validEnv(), "RECEPTOR_ADDR", "nope"), true, "RECEPTOR_ADDR"},
	}
	for _, p := range probes {
		t.Run(p.bin+"/"+p.name, func(t *testing.T) {
			t.Parallel()
			out, code := runBinary(t, binary(t, p.bin), p.env)
			line := errorLine(out)
			if p.mustFail && code == 0 {
				t.Errorf("%s terminó con código 0; debía fallar al arrancar\n%s", p.bin, out)
			}
			if !strings.Contains(line, p.varName) {
				t.Logf("DUDOSO: %s (código %d): el mensaje no nombra %s: %q", p.bin, code, p.varName, line)
			}
			if strings.Contains(out, "s3cr3t-adv") {
				t.Logf("DUDOSO: %s escribió la contraseña en el log: %s", p.bin, out)
			}
		})
	}
}
