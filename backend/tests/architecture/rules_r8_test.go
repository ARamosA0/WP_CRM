package architecture_test

import (
	"reflect"
	"testing"

	"github.com/ARamosA0/WP_CRM/backend/tests/architecture"
)

const testcontainersPostgres = "github.com/testcontainers/testcontainers-go/modules/postgres"

func TestCheck_R8_OnlyTestsImportTestcontainers(t *testing.T) {
	cases := []struct {
		name, pkg, imp string
	}{
		{"platform", p("platform/database"), testcontainersPostgres},
		{"shared", p("shared/tx"), testcontainersPostgres},
		{"workers", p("workers"), testcontainersPostgres},
		{"cmd", mod + "/cmd/api", testcontainersPostgres},
		{"infrastructure de un módulo", p("modules/auth/infrastructure"), testcontainersPostgres},
		{"application de un módulo", p("modules/auth/application"), testcontainersPostgres},
		{"migrations", mod + "/migrations", testcontainersPostgres},
		{"raíz del módulo Go", mod, testcontainersPostgres},
		{"otra carpeta de internal", p("other"), testcontainersPostgres},
		{"raíz de testcontainers-go", p("platform/database"), "github.com/testcontainers/testcontainers-go"},
		{"otro repositorio de testcontainers", p("platform/database"), "github.com/testcontainers/other"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := architecture.Check(mod, []architecture.Pkg{{Path: c.pkg, Imports: []string{c.imp}}})
			want := []architecture.Violation{{Pkg: c.pkg, Import: c.imp, Rule: "R8"}}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("got %+v, want %+v", got, want)
			}
		})
	}
}

func TestCheck_R8_TestsMayImportTestcontainers(t *testing.T) {
	pkgs := []architecture.Pkg{
		{Path: mod + "/tests/testkit", Imports: []string{testcontainersPostgres, "github.com/testcontainers/testcontainers-go"}},
		{Path: mod + "/tests/integration", Imports: []string{testcontainersPostgres}},
	}
	if got := architecture.Check(mod, pkgs); len(got) != 0 {
		t.Fatalf("violaciones inesperadas: %+v", got)
	}
}
