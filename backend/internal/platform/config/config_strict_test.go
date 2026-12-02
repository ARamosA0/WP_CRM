package config_test

import (
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/ARamosA0/WP_CRM/backend/internal/platform/config"
)

// A browser sends Origin as lowercase scheme://host[:port], without the
// default port and without anything after the host. A value written any
// other way would never match, so it is rejected at startup.
func TestLoad_PublicOriginMustBeWrittenAsBrowsersSendIt(t *testing.T) {
	for _, origin := range []string{
		"http://localhost:5173#",
		"HTTP://LOCALHOST:5173",
		"http://LOCALHOST:5173",
		"Https://app.example.pe",
		"https://app.example.pe:",
		"https://app.example.pe:443",
		"http://localhost:80",
	} {
		_, err := config.Load(minimal(map[string]string{"PUBLIC_ORIGIN": origin}))
		if err == nil || !strings.Contains(err.Error(), "PUBLIC_ORIGIN") {
			t.Errorf("%q: err = %v", origin, err)
		}
	}
}

func TestLoad_PublicOriginWithNonDefaultPortOrIPIsValid(t *testing.T) {
	for _, origin := range []string{
		"https://app.example.pe:8443",
		"http://localhost:443",
		"http://127.0.0.1:5173",
		"http://[::1]:5173",
	} {
		cfg, err := config.Load(minimal(map[string]string{"PUBLIC_ORIGIN": origin}))
		if err != nil {
			t.Errorf("%q: %v", origin, err)
			continue
		}
		if cfg.PublicOrigin != origin {
			t.Errorf("PublicOrigin = %q, want %q", cfg.PublicOrigin, origin)
		}
	}
}

func TestLoad_EnvMustBeAKnownEnvironment(t *testing.T) {
	for _, env := range []string{"prod", "Production", "dev", "test", "local"} {
		_, err := config.Load(minimal(map[string]string{"ENV": env}))
		if err == nil || !strings.Contains(err.Error(), "ENV") {
			t.Errorf("ENV=%q: err = %v", env, err)
		}
	}
	for _, env := range []string{"development", "staging", "production"} {
		cfg, err := config.Load(minimal(map[string]string{"ENV": env}))
		if err != nil || cfg.Env != env {
			t.Errorf("ENV=%q: env = %q, err = %v", env, cfg.Env, err)
		}
	}
}

// The validation of DEFAULT_TIMEZONE must not depend on the zoneinfo files
// of the host: minimal images (alpine, distroless) do not ship them. The
// host always has them during the tests, so the check is that the package
// embeds the database by importing time/tzdata.
func TestConfig_EmbedsTimezoneDatabase(t *testing.T) {
	out, err := exec.CommandContext(t.Context(), "go", "list", "-deps", ".").Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}
	if !slices.Contains(strings.Fields(string(out)), "time/tzdata") {
		t.Fatal("el paquete config no importa time/tzdata")
	}
}
