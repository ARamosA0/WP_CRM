package architecture_test

import (
	"reflect"
	"testing"

	"github.com/ARamosA0/WP_CRM/backend/tests/architecture"
)

const mod = "github.com/ARamosA0/WP_CRM/backend"

func p(s string) string { return mod + "/internal/" + s }

func TestCheck_Rules(t *testing.T) {
	cases := []struct {
		name, pkg, imp, rule string
	}{
		{"R1 módulo importa otro módulo", p("modules/sales/application"), p("modules/leads/domain"), "R1"},
		{"R2 domain importa application", p("modules/leads/domain"), p("modules/leads/application"), "R2"},
		{"R2 domain importa platform", p("modules/leads/domain"), p("platform/database"), "R2"},
		{"R3 application importa infrastructure", p("modules/leads/application"), p("modules/leads/infrastructure"), "R3"},
		{"R3 application importa platform", p("modules/leads/application"), p("platform/eventbus"), "R3"},
		{"R4 infrastructure importa delivery", p("modules/leads/infrastructure"), p("modules/leads/delivery"), "R4"},
		{"R5 platform importa modules", p("platform/httpserver"), p("modules/auth/delivery"), "R5"},
		{"R5 shared importa modules", p("shared/events"), p("modules/auth/domain"), "R5"},
		{"R6 shared importa platform", p("shared/notifications"), p("platform/config"), "R6"},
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

func TestCheck_AllowedImports(t *testing.T) {
	pkgs := []architecture.Pkg{
		{Path: mod + "/cmd/api", Imports: []string{p("modules/auth/delivery"), p("modules/users/application")}},
		{Path: p("workers"), Imports: []string{p("modules/organizations/delivery")}},
		{Path: p("modules/auth/delivery"), Imports: []string{p("modules/auth/application"), p("modules/auth/domain"), p("platform/httpserver"), p("shared/apperr")}},
		{Path: p("modules/auth/infrastructure"), Imports: []string{p("modules/auth/domain"), p("modules/auth/application"), p("platform/database")}},
		{Path: p("modules/auth/application"), Imports: []string{p("modules/auth/domain"), p("shared/tx"), "github.com/google/uuid"}},
		{Path: p("modules/auth/domain"), Imports: []string{p("shared/apperr"), "time", "github.com/google/uuid"}},
		{Path: p("platform/httpserver"), Imports: []string{p("shared/apperr")}},
	}
	if got := architecture.Check(mod, pkgs); len(got) != 0 {
		t.Fatalf("violaciones inesperadas: %+v", got)
	}
}
