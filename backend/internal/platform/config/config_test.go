package config_test

import (
	"strings"
	"testing"
	"time"

	"github.com/ARamosA0/WP_CRM/backend/internal/platform/config"
)

func TestLoad_DefaultsAndRequired(t *testing.T) {
	env := map[string]string{"DATABASE_URL": "postgres://app", "MIGRATIONS_DATABASE_URL": "postgres://owner", "PUBLIC_ORIGIN": "http://localhost:5173"}
	cfg, err := config.Load(func(k string) string { return env[k] })
	if err != nil {
		t.Fatal(err)
	}
	if cfg.HTTPAddr != ":8080" || cfg.ReceptorAddr != ":8081" || cfg.WorkersAddr != ":8082" {
		t.Fatalf("addrs = %+v", cfg)
	}
	if cfg.DefaultTimezone != "America/Lima" {
		t.Fatalf("tz = %q", cfg.DefaultTimezone)
	}
	if cfg.SessionTTL != 720*time.Hour || !cfg.CookieSecure {
		t.Fatalf("sesión = %v %v", cfg.SessionTTL, cfg.CookieSecure)
	}

	_, err = config.Load(func(string) string { return "" })
	if err == nil || !strings.Contains(err.Error(), "DATABASE_URL") {
		t.Fatalf("err = %v", err)
	}
}

// minimal returns the smallest valid environment plus the given overrides.
func minimal(overrides map[string]string) func(string) string {
	env := map[string]string{
		"DATABASE_URL":  "postgres://app",
		"PUBLIC_ORIGIN": "http://localhost:5173",
	}
	for k, v := range overrides {
		env[k] = v
	}
	return func(k string) string { return env[k] }
}

func TestLoad_OtherDefaults(t *testing.T) {
	cfg, err := config.Load(minimal(nil))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Env != "development" || cfg.SMTPAddr != "localhost:1025" || cfg.MailFrom != "no-responder@localhost" {
		t.Fatalf("cfg = %+v", cfg)
	}
	if cfg.MigrationsDatabaseURL != "" {
		t.Fatalf("MIGRATIONS_DATABASE_URL es opcional, got %q", cfg.MigrationsDatabaseURL)
	}
	if cfg.DatabaseURL != "postgres://app" || cfg.PublicOrigin != "http://localhost:5173" {
		t.Fatalf("cfg = %+v", cfg)
	}
}

func TestLoad_ReadsEveryVariable(t *testing.T) {
	cfg, err := config.Load(minimal(map[string]string{
		"ENV":                     "production",
		"HTTP_ADDR":               ":9000",
		"RECEPTOR_ADDR":           ":9001",
		"WORKERS_ADDR":            ":9002",
		"MIGRATIONS_DATABASE_URL": "postgres://owner",
		"DEFAULT_TIMEZONE":        "America/Bogota",
		"SESSION_TTL":             "24h",
		"COOKIE_SECURE":           "false",
		"SMTP_ADDR":               "smtp.example.com:587",
		"MAIL_FROM":               "hola@example.com",
	}))
	if err != nil {
		t.Fatal(err)
	}
	want := config.Config{
		Env:                   "production",
		HTTPAddr:              ":9000",
		ReceptorAddr:          ":9001",
		WorkersAddr:           ":9002",
		DatabaseURL:           "postgres://app",
		MigrationsDatabaseURL: "postgres://owner",
		DefaultTimezone:       "America/Bogota",
		SessionTTL:            24 * time.Hour,
		CookieSecure:          false,
		PublicOrigin:          "http://localhost:5173",
		SMTPAddr:              "smtp.example.com:587",
		MailFrom:              "hola@example.com",
	}
	if cfg != want {
		t.Fatalf("cfg = %+v\nwant %+v", cfg, want)
	}
}

func TestLoad_MissingPublicOrigin_NamesTheVariable(t *testing.T) {
	_, err := config.Load(minimal(map[string]string{"PUBLIC_ORIGIN": ""}))
	if err == nil || !strings.Contains(err.Error(), "PUBLIC_ORIGIN") {
		t.Fatalf("err = %v", err)
	}
}

func TestLoad_MissingVariables_AreAllReported(t *testing.T) {
	_, err := config.Load(func(string) string { return "" })
	if err == nil || !strings.Contains(err.Error(), "DATABASE_URL") || !strings.Contains(err.Error(), "PUBLIC_ORIGIN") {
		t.Fatalf("err = %v", err)
	}
}

func TestLoad_InvalidValues_NameTheVariable(t *testing.T) {
	cases := []struct{ name, value string }{
		{"DEFAULT_TIMEZONE", "America/Nowhere"},
		{"SESSION_TTL", "30 días"},
		{"SESSION_TTL", "0s"},
		{"SESSION_TTL", "-1h"},
		{"COOKIE_SECURE", "sí"},
		{"PUBLIC_ORIGIN", "localhost:5173"},
		{"PUBLIC_ORIGIN", "http://localhost:5173/"},
		{"PUBLIC_ORIGIN", "http://localhost:5173/app"},
		{"PUBLIC_ORIGIN", "ftp://localhost"},
		{"PUBLIC_ORIGIN", "http://localhost:5173?x=1"},
	}
	for _, c := range cases {
		_, err := config.Load(minimal(map[string]string{c.name: c.value}))
		if err == nil || !strings.Contains(err.Error(), c.name) {
			t.Errorf("%s=%q: err = %v", c.name, c.value, err)
		}
	}
}

func TestLoad_ValidPublicOrigins(t *testing.T) {
	for _, origin := range []string{"http://localhost:5173", "https://app.example.pe"} {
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
