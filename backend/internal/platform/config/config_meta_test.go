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
