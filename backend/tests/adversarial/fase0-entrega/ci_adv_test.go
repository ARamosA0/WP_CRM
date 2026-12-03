package adversarial_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

type workflow struct {
	On          map[string]any `yaml:"on"`
	Permissions any            `yaml:"permissions"`
	Jobs        map[string]job `yaml:"jobs"`
}

type job struct {
	Name        string `yaml:"name"`
	Needs       any    `yaml:"needs"`
	Permissions any    `yaml:"permissions"`
	Steps       []step `yaml:"steps"`
}

type step struct {
	Uses string         `yaml:"uses"`
	Run  string         `yaml:"run"`
	With map[string]any `yaml:"with"`
}

func readRepoFile(t *testing.T, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(repoRoot, rel)) //nolint:gosec // G304: fixed paths of the repository.
	if err != nil {
		t.Fatalf("leer %s: %v", rel, err)
	}
	return string(b)
}

func loadWorkflow(t *testing.T) workflow {
	t.Helper()
	var w workflow
	if err := yaml.Unmarshal([]byte(readRepoFile(t, ".github/workflows/ci.yml")), &w); err != nil {
		t.Fatalf("ci.yml no es YAML válido: %v", err)
	}
	if len(w.Jobs) == 0 {
		t.Fatal("ci.yml no define jobs")
	}
	return w
}

// makePrereqs returns the prerequisites of target in the Makefile.
func makePrereqs(t *testing.T, target string) []string {
	t.Helper()
	for l := range strings.SplitSeq(readRepoFile(t, "Makefile"), "\n") {
		if rest, ok := strings.CutPrefix(l, target+":"); ok && !strings.HasPrefix(rest, "=") {
			return strings.Fields(rest)
		}
	}
	t.Fatalf("el Makefile no define %s", target)
	return nil
}

// makeRecipe returns the recipe lines of target in the Makefile.
func makeRecipe(t *testing.T, target string) []string {
	t.Helper()
	var out []string
	in := false
	for l := range strings.SplitSeq(readRepoFile(t, "Makefile"), "\n") {
		switch {
		case strings.HasPrefix(l, target+":"):
			in = true
		case in && strings.HasPrefix(l, "\t"):
			out = append(out, strings.TrimSpace(l))
		case in:
			return out
		}
	}
	return out
}

var makeCall = regexp.MustCompile(`(?:^|[;&|(]\s*)make((?:\s+[^\s;&|)]+)*)`)

// makeTargets returns the make targets that the run steps of j invoke.
func makeTargets(j job) []string {
	var out []string
	for _, s := range j.Steps {
		for l := range strings.SplitSeq(s.Run, "\n") {
			for _, m := range makeCall.FindAllStringSubmatch(strings.TrimSpace(l), -1) {
				for _, f := range strings.Fields(m[1]) {
					if !strings.HasPrefix(f, "-") && !strings.Contains(f, "=") {
						out = append(out, f)
					}
				}
			}
		}
	}
	return out
}

// Tarea 22: "Los jobs ejecutan los mismos objetivos que make ci, así que el
// resultado local y el remoto son el mismo" (y el comentario de ci.yml:
// "Cada job corre objetivos del Makefile, así que local y remoto verifican
// lo mismo"). La misma Tarea 22 lista el job backend sin test-unit, que es
// test-integration con -short: se acepta esa única ausencia solo si
// test-integration de verdad corre todo lo de test-unit (ninguna prueba
// corre únicamente con -short).
func TestAdv_CI_RunsTheSameTargetsAsMakeCI(t *testing.T) {
	t.Parallel()
	w := loadWorkflow(t)
	ci := makePrereqs(t, "ci")

	var remote []string
	for name, j := range w.Jobs {
		ts := makeTargets(j)
		t.Logf("job %s: make %v", name, ts)
		remote = append(remote, ts...)
	}
	slices.Sort(remote)
	remote = slices.Compact(remote)

	for _, target := range ci {
		if slices.Contains(remote, target) {
			continue
		}
		if target == "test-unit" && slices.Contains(remote, "test-integration") {
			continue // checked below
		}
		t.Errorf("make ci corre %q pero ningún job de ci.yml lo corre", target)
	}
	for _, target := range remote {
		if !slices.Contains(ci, target) {
			t.Errorf("ci.yml corre make %q, que no está en make ci", target)
		}
	}

	// test-unit ⊆ test-integration.
	unit, integ := strings.Join(makeRecipe(t, "test-unit"), " "), strings.Join(makeRecipe(t, "test-integration"), " ")
	if !strings.Contains(unit, "-short") || strings.Contains(integ, "-short") || !strings.Contains(integ, "./...") {
		t.Errorf("test-integration no es test-unit sin -short: test-unit=%q test-integration=%q", unit, integ)
	}
	// Built in two pieces so this file does not match itself.
	onlyShort := "!" + "testing.Short()"
	err := filepath.WalkDir(backendRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, "_test.go") {
			return err
		}
		b, err := os.ReadFile(path) //nolint:gosec // G304: walking the repository's own test files.
		if err != nil {
			return err
		}
		if strings.Contains(string(b), onlyShort) {
			t.Errorf("%s tiene pruebas que corren solo con -short: test-integration no las cubre y ci.yml no corre test-unit", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Tarea 22 (disparadores y jobs) y proteccion-de-ramas.md: los checks
// obligatorios son backend, frontend, e2e y docker, que GitHub toma del
// `name` de cada job. e2e depende de backend y frontend; setup-go con Go
// 1.27 (go.mod) y setup-node 26.
func TestAdv_CI_TriggersJobsAndRequiredChecks(t *testing.T) {
	t.Parallel()
	w := loadWorkflow(t)
	for _, ev := range []string{"pull_request", "push"} {
		cfg, _ := w.On[ev].(map[string]any)
		branches, _ := cfg["branches"].([]any)
		for _, b := range []string{"dev", "main"} {
			if !slices.Contains(branches, any(b)) {
				t.Errorf("on.%s.branches = %v, falta %q", ev, branches, b)
			}
		}
	}

	var names []string
	for _, j := range w.Jobs {
		names = append(names, j.Name)
	}
	slices.Sort(names)
	doc := readRepoFile(t, "docs/process/proteccion-de-ramas.md")
	var required []string
	for _, m := range regexp.MustCompile(`"context":\s*"([^"]+)"`).FindAllStringSubmatch(doc, -1) {
		required = append(required, m[1])
	}
	slices.Sort(required)
	required = slices.Compact(required)
	if want := []string{"backend", "docker", "e2e", "frontend"}; !slices.Equal(required, want) {
		t.Errorf("checks obligatorios en proteccion-de-ramas.md = %v, want %v", required, want)
	}
	if !slices.Equal(names, required) {
		t.Errorf("nombres de los jobs %v ≠ checks obligatorios %v: la protección esperaría un check que nunca llega", names, required)
	}

	e2e, ok := w.Jobs["e2e"]
	if !ok {
		t.Fatal("ci.yml no tiene el job e2e")
	}
	var needs []string
	switch n := e2e.Needs.(type) {
	case string:
		needs = []string{n}
	case []any:
		for _, x := range n {
			s, _ := x.(string)
			needs = append(needs, s)
		}
	}
	for _, want := range []string{"backend", "frontend"} {
		if !slices.Contains(needs, want) {
			t.Errorf("e2e.needs = %v, falta %s", needs, want)
		}
	}

	goMod := readRepoFile(t, "backend/go.mod")
	for name, j := range w.Jobs {
		for _, s := range j.Steps {
			switch {
			case strings.HasPrefix(s.Uses, "actions/setup-go@"):
				file, _ := s.With["go-version-file"].(string)
				ver, _ := s.With["go-version"].(string)
				fromGoMod := file == "backend/go.mod" && strings.Contains(goMod, "\ngo 1.27")
				if !fromGoMod && !strings.HasPrefix(ver, "1.27") {
					t.Errorf("job %s: setup-go no fija Go 1.27: %v", name, s.With)
				}
			case strings.HasPrefix(s.Uses, "actions/setup-node@"):
				if v := s.With["node-version"]; v != 26 && v != "26" {
					t.Errorf("job %s: setup-node node-version = %v, want 26", name, v)
				}
			}
		}
	}
}

// Pedido explícito de la Tarea 23 (ataque): el workflow no tiene permisos
// de escritura. ci.yml declara `permissions: contents: read`; ningún job
// puede ampliarlo, ni el workflow usar disparadores que corren con el token
// de escritura del repositorio sobre código ajeno.
func TestAdv_CI_HasNoWritePermissions(t *testing.T) {
	t.Parallel()
	w := loadWorkflow(t)
	check := func(where string, p any) {
		switch v := p.(type) {
		case nil:
			if where == "workflow" {
				t.Errorf("%s: sin `permissions`, el token toma los permisos por defecto del repositorio (pueden ser de escritura)", where)
			}
		case string:
			if v != "read-all" && v != "{}" {
				t.Errorf("%s: permissions = %q", where, v)
			}
		case map[string]any:
			for scope, level := range v {
				if level != "read" && level != "none" {
					t.Errorf("%s: permissions.%s = %v (solo read o none)", where, scope, level)
				}
			}
		default:
			t.Errorf("%s: permissions con forma inesperada: %#v", where, p)
		}
	}
	check("workflow", w.Permissions)
	for name, j := range w.Jobs {
		check("job "+name, j.Permissions)
	}
	for _, ev := range []string{"pull_request_target", "workflow_run"} {
		if _, ok := w.On[ev]; ok {
			t.Errorf("ci.yml se dispara con %s, que corre con el token de escritura sobre código de un fork", ev)
		}
	}
	raw := readRepoFile(t, ".github/workflows/ci.yml")
	if strings.Contains(raw, "secrets.") || strings.Contains(raw, "secrets: inherit") {
		t.Errorf("ci.yml usa secretos; el pipeline no debería necesitarlos")
	}
	for name, j := range w.Jobs {
		for _, s := range j.Steps {
			if strings.HasPrefix(s.Uses, "actions/checkout@") && s.With["persist-credentials"] != false {
				t.Logf("DUDOSO: job %s: actions/checkout deja el GITHUB_TOKEN (de solo lectura) en .git/config; persist-credentials: false lo evitaría", name)
			}
		}
	}
}
