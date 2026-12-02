package architecture_test

import (
	"reflect"
	"slices"
	"testing"

	"github.com/ARamosA0/WP_CRM/backend/tests/architecture"
)

func TestCheck_EdgeViolations(t *testing.T) {
	cases := []struct {
		name, pkg, imp, rule string
	}{
		{"subpaquete de infrastructure importa subpaquete de delivery", p("modules/auth/infrastructure/postgres"), p("modules/auth/delivery/http"), "R4"},
		{"subpaquete de domain importa subpaquete de application", p("modules/auth/domain/session"), p("modules/auth/application/signup"), "R2"},
		{"subpaquete de application importa subpaquete de infrastructure", p("modules/auth/application/signup"), p("modules/auth/infrastructure/postgres"), "R3"},
		{"subpaquete de platform importa modules", p("platform/database/pool"), p("modules/auth/domain"), "R5"},
		{"subpaquete de shared importa platform", p("shared/events/outbox"), p("platform/database"), "R6"},
		{"módulo de nombre parecido es otro módulo", p("modules/auth/domain"), p("modules/authz/domain"), "R1"},
		{"capa desconocida importa otro módulo", p("modules/auth/ports"), p("modules/users/domain"), "R1"},
		{"raíz del módulo importa otro módulo", p("modules/auth"), p("modules/users/application"), "R1"},
		{"domain importa una capa desconocida", p("modules/auth/domain"), p("modules/auth/ports"), "R2"},
		{"domain importa la raíz del módulo", p("modules/auth/domain"), p("modules/auth"), "R2"},
		{"application importa una capa desconocida", p("modules/auth/application"), p("modules/auth/ports"), "R3"},
		{"application importa delivery", p("modules/auth/application"), p("modules/auth/delivery"), "R3"},
		{"application importa workers", p("modules/auth/application"), p("workers"), "R3"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := architecture.Check(mod, []architecture.Pkg{{Path: c.pkg, Imports: []string{c.imp}}})
			want := []architecture.Violation{{Pkg: c.pkg, Import: c.imp, Rule: c.rule}}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("got %+v, want %+v", got, want)
			}
		})
	}
}

func TestCheck_EdgeAllowedImports(t *testing.T) {
	pkgs := []architecture.Pkg{
		// Una capa puede importar sus propios subpaquetes.
		{Path: p("modules/auth/domain/session"), Imports: []string{p("modules/auth/domain")}},
		{Path: p("modules/auth/application/signup"), Imports: []string{p("modules/auth/application"), p("modules/auth/domain/session")}},
		// Las capas desconocidas y la raíz del módulo solo siguen R1.
		{Path: p("modules/auth"), Imports: []string{p("modules/auth/delivery"), p("modules/auth/infrastructure")}},
		{Path: p("modules/auth/ports"), Imports: []string{p("modules/auth/delivery"), p("platform/database")}},
		// Prefijos parecidos no cuentan como platform ni modules.
		{Path: p("shared/events"), Imports: []string{p("platformx/config"), mod + "x/internal/platform/config"}},
		{Path: p("platform/httpserver"), Imports: []string{p("modulesx/auth"), mod + "x/internal/modules/auth/domain"}},
		// Los paquetes fuera de la estructura (tests/, migrations/...) no tienen reglas.
		{Path: mod + "/tests/integration", Imports: []string{p("modules/auth/application"), p("modules/users/domain"), p("workers")}},
	}
	if got := architecture.Check(mod, pkgs); len(got) != 0 {
		t.Fatalf("violaciones inesperadas: %+v", got)
	}
}

func TestCheck_R7_OnlyCompositionRootsConnectModules(t *testing.T) {
	cases := []struct {
		name, pkg, imp string
	}{
		{"paquete interno fuera de la estructura importa un módulo", p("bootstrap"), p("modules/auth/application")},
		{"paquete interno fuera de la estructura importa workers", p("bootstrap"), p("workers")},
		{"delivery importa workers", p("modules/auth/delivery"), p("workers/handlers")},
		{"infrastructure importa cmd", p("modules/auth/infrastructure"), mod + "/cmd/api/wiring"},
		{"platform importa workers", p("platform/eventbus"), p("workers")},
		{"shared importa cmd", p("shared/events"), mod + "/cmd/workers"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := architecture.Check(mod, []architecture.Pkg{{Path: c.pkg, Imports: []string{c.imp}}})
			want := []architecture.Violation{{Pkg: c.pkg, Import: c.imp, Rule: "R7"}}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("got %+v, want %+v", got, want)
			}
		})
	}
}

func TestCheck_SortsByPkgThenImport(t *testing.T) {
	pkgs := []architecture.Pkg{
		{Path: p("shared/events"), Imports: []string{p("platform/database"), p("modules/auth/domain")}},
		{Path: p("modules/sales/domain"), Imports: []string{p("modules/leads/domain")}},
	}
	want := []architecture.Violation{
		{Pkg: p("modules/sales/domain"), Import: p("modules/leads/domain"), Rule: "R1"},
		{Pkg: p("shared/events"), Import: p("modules/auth/domain"), Rule: "R5"},
		{Pkg: p("shared/events"), Import: p("platform/database"), Rule: "R6"},
	}
	if got := architecture.Check(mod, pkgs); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestLoadPackages_ListsProductionImportsOfModulePackages(t *testing.T) {
	imports := map[string][]string{}
	for _, pkg := range architecture.LoadPackages(t, "../..") {
		imports[pkg.Path] = pkg.Imports
	}

	api, ok := imports[mod+"/cmd/api"]
	if !ok {
		t.Fatalf("cmd/api no aparece entre los paquetes: %v", imports)
	}
	if !slices.Contains(api, p("platform/httpserver")) {
		t.Fatalf("cmd/api debería importar platform/httpserver: %v", api)
	}

	srv, ok := imports[p("platform/httpserver")]
	if !ok {
		t.Fatalf("platform/httpserver no aparece entre los paquetes: %v", imports)
	}
	// net/http/httptest solo lo importan las pruebas de httpserver.
	if slices.Contains(srv, "net/http/httptest") {
		t.Fatalf("Imports no debe incluir importaciones de pruebas: %v", srv)
	}
}
