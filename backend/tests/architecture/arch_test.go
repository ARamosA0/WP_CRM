package architecture_test

import (
	"testing"

	"github.com/ARamosA0/WP_CRM/backend/tests/architecture"
)

func TestRepositoryRespectsArchitecture(t *testing.T) {
	pkgs := architecture.LoadPackages(t, "../..")
	if v := architecture.Check(mod, pkgs); len(v) != 0 {
		t.Fatalf("violaciones de arquitectura: %+v", v)
	}
}
