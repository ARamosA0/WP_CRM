package config_test

import (
	"strings"
	"testing"

	"github.com/ARamosA0/WP_CRM/backend/internal/platform/config"
)

func TestLoad_ReadsMetaWebhookVariables(t *testing.T) {
	cfg, err := config.Load(minimal(map[string]string{ //nolint:gosec // G101: fake values of the test.
		"META_WEBHOOK_VERIFY_TOKEN": "token-de-verificacion",
		"META_APP_SECRET":           "secreto-de-la-app",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MetaWebhookVerifyToken != "token-de-verificacion" || cfg.MetaAppSecret != "secreto-de-la-app" {
		t.Fatalf("verify token = %q, app secret = %q", cfg.MetaWebhookVerifyToken, cfg.MetaAppSecret)
	}
}

// Without the verify token anyone could subscribe the webhook URL with an
// empty token, and without the app secret anyone could sign notifications:
// the receptor must not start.
func TestRequireMetaWebhooks_NamesEachMissingVariable(t *testing.T) {
	cfg, err := config.Load(minimal(nil))
	if err != nil {
		t.Fatal(err)
	}
	err = cfg.RequireMetaWebhooks()
	if err == nil {
		t.Fatal("RequireMetaWebhooks() = nil without the Meta variables")
	}
	for _, name := range []string{"META_WEBHOOK_VERIFY_TOKEN", "META_APP_SECRET"} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("error %q does not name %s", err, name)
		}
	}

	cfg.MetaWebhookVerifyToken, cfg.MetaAppSecret = "token", "secreto"
	if err := cfg.RequireMetaWebhooks(); err != nil {
		t.Fatalf("RequireMetaWebhooks() = %v with both variables set", err)
	}
}

func TestLoad_ReadsMetaConnectVariables(t *testing.T) {
	cfg, err := config.Load(minimal(map[string]string{ //nolint:gosec // G101: fake values of the test.
		"META_APP_ID":          "1234567890",
		"META_CONFIG_ID":       "9876543210",
		"META_GRAPH_URL":       "http://127.0.0.1:9999",
		"META_GRAPH_VERSION":   "v27.0",
		"TOKEN_ENCRYPTION_KEY": "MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY=",
	}))
	if err != nil {
		t.Fatal(err)
	}
	got := [5]string{cfg.MetaAppID, cfg.MetaConfigID, cfg.MetaGraphURL, cfg.MetaGraphVersion, cfg.TokenEncryptionKey}
	want := [5]string{"1234567890", "9876543210", "http://127.0.0.1:9999", "v27.0", "MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY="}
	if got != want {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// The API connects numbers: without the Meta app it cannot open Embedded
// Signup, and without a valid key it cannot keep the tokens encrypted.
func TestRequireMetaConnect_NamesEachMissingOrInvalidVariable(t *testing.T) {
	cfg, err := config.Load(minimal(nil))
	if err != nil {
		t.Fatal(err)
	}
	err = cfg.RequireMetaConnect()
	if err == nil {
		t.Fatal("RequireMetaConnect() = nil without the Meta variables")
	}
	for _, name := range []string{"META_APP_ID", "META_CONFIG_ID", "META_APP_SECRET", "TOKEN_ENCRYPTION_KEY"} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("error %q does not name %s", err, name)
		}
	}

	cfg.MetaAppID, cfg.MetaConfigID, cfg.MetaAppSecret = "1", "2", "secreto"
	for _, bad := range []string{"no es base64!", "MDEyMzQ1Njc4OWFiY2RlZg=="} { // the second is 16 bytes
		cfg.TokenEncryptionKey = bad
		if err := cfg.RequireMetaConnect(); err == nil || !strings.Contains(err.Error(), "TOKEN_ENCRYPTION_KEY") {
			t.Errorf("TOKEN_ENCRYPTION_KEY=%q: error = %v, want one naming the variable", bad, err)
		}
	}

	cfg.TokenEncryptionKey = "MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY="
	if err := cfg.RequireMetaConnect(); err != nil {
		t.Fatalf("RequireMetaConnect() = %v with every variable valid", err)
	}
}
