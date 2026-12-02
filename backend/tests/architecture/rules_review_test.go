package architecture_test

import (
	"reflect"
	"testing"

	"github.com/ARamosA0/WP_CRM/backend/tests/architecture"
)

func TestCheck_ReviewViolations(t *testing.T) {
	cases := []struct {
		name, pkg, imp, rule string
	}{
		// R7 también fuera de internal/ y cmd/.
		{"api importa un módulo", mod + "/api", p("modules/auth/delivery"), "R7"},
		{"migrations importa un módulo", mod + "/migrations", p("modules/auth/infrastructure"), "R7"},
		{"carpeta nueva de primer nivel importa un módulo", mod + "/pkg/x", p("modules/auth/application"), "R7"},
		{"raíz del módulo Go importa un módulo", mod, p("modules/auth/domain"), "R7"},
		{"carpeta nueva de primer nivel importa workers", mod + "/pkg/x", p("workers"), "R7"},
		{"delivery importa tests", p("modules/auth/delivery"), mod + "/tests/testkit", "R7"},
		{"platform importa tests", p("platform/database"), mod + "/tests/testkit", "R7"},
		// La raíz del módulo Go es parte del módulo, no una dependencia externa.
		{"domain importa la raíz del módulo Go", p("modules/auth/domain"), mod, "R2"},
		{"application importa la raíz del módulo Go", p("modules/auth/application"), mod, "R3"},
		// domain no usa librerías de infraestructura.
		{"domain importa database/sql", p("modules/auth/domain"), "database/sql", "R2"},
		{"domain importa net/http", p("modules/auth/domain"), "net/http", "R2"},
		{"domain importa pgx", p("modules/auth/domain"), "github.com/jackc/pgx/v5", "R2"},
		{"subpaquete de domain importa un subpaquete de pgx", p("modules/auth/domain/session"), "github.com/jackc/pgx/v5/pgxpool", "R2"},
		{"domain importa goose", p("modules/auth/domain"), "github.com/pressly/goose/v3", "R2"},
		{"domain importa testcontainers", p("modules/auth/domain"), "github.com/testcontainers/testcontainers-go/modules/postgres", "R2"},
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

func TestCheck_ReviewAllowedImports(t *testing.T) {
	pkgs := []architecture.Pkg{
		// tests/ es raíz de composición de las pruebas: puede importar todo.
		{Path: mod + "/tests/integration", Imports: []string{p("modules/auth/application"), p("modules/users/domain"), p("workers"), mod + "/tests/testkit"}},
		// domain sí puede usar el resto de la biblioteca estándar.
		{Path: p("modules/auth/domain"), Imports: []string{"net/mail", "net/url", "net/netip"}},
		// La lista de librerías prohibidas es solo para domain.
		{Path: p("modules/auth/infrastructure"), Imports: []string{"database/sql", "github.com/jackc/pgx/v5/pgxpool"}},
		{Path: p("modules/auth/delivery"), Imports: []string{"net/http"}},
	}
	if got := architecture.Check(mod, pkgs); len(got) != 0 {
		t.Fatalf("violaciones inesperadas: %+v", got)
	}
}

// El módulo de testdata/fixture tiene su propio go.mod, así que "./..." desde
// backend no lo incluye. Tiene una violación en código de producción (R1) y
// una importación que solo aparece en un _test.go (sería R2).
func TestLoadPackages_FixtureReportsOnlyProductionViolations(t *testing.T) {
	const fixture = "example.com/fixture"
	got := architecture.Check(fixture, architecture.LoadPackages(t, "testdata/fixture"))
	want := []architecture.Violation{{
		Pkg:    fixture + "/internal/modules/alpha/domain",
		Import: fixture + "/internal/modules/beta/domain",
		Rule:   "R1",
	}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}
