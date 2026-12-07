// Package config loads the process configuration from environment variables.
package config

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	// Embedded zone database: DEFAULT_TIMEZONE and the business hours must
	// work in minimal images without /usr/share/zoneinfo.
	_ "time/tzdata"
)

// envs are the accepted values of ENV.
var envs = []string{"development", "staging", "production"}

// Config is the configuration shared by the backend processes.
type Config struct {
	// Env names the environment: development, staging or production.
	Env string
	// HTTPAddr, ReceptorAddr and WorkersAddr are the listen addresses of the
	// api, receptor and workers processes.
	HTTPAddr     string
	ReceptorAddr string
	WorkersAddr  string
	// DatabaseURL connects as the application role, which is neither
	// superuser nor BYPASSRLS.
	DatabaseURL string
	// MigrationsDatabaseURL connects as the role that owns the schema. Only
	// the migrate command needs it, so it is optional here.
	MigrationsDatabaseURL string
	// DefaultTimezone is an IANA zone name, America/Lima by default.
	DefaultTimezone string
	// SessionTTL is how long a session cookie stays valid.
	SessionTTL time.Duration
	// CookieSecure sets the Secure attribute of the session cookie.
	CookieSecure bool
	// PublicOrigin is the origin of the app (scheme://host[:port]), used to
	// check the Origin header of mutating requests.
	PublicOrigin string
	// SMTPAddr is the host:port of the outgoing mail server.
	SMTPAddr string
	// MailFrom is the sender address of transactional mail.
	MailFrom string
	// MetaWebhookVerifyToken is the verify token set in the App Dashboard of
	// Meta; the receptor answers Meta's webhook verification with it.
	MetaWebhookVerifyToken string
	// MetaAppSecret is the secret of the Meta app; it signs every webhook
	// notification (X-Hub-Signature-256).
	MetaAppSecret string
	// MetaAppID is the id of the Meta app; the browser loads the Facebook
	// SDK with it.
	MetaAppID string
	// MetaConfigID is the Embedded Signup configuration of the Meta app.
	MetaConfigID string
	// MetaGraphURL is the base URL of the Graph API (a fake one in tests);
	// empty means the real one.
	MetaGraphURL string
	// MetaGraphVersion is the Graph API version, such as v26.0; empty means
	// the one the channels module was written for.
	MetaGraphVersion string
	// TokenEncryptionKey is the base64 of the 32-byte key that encrypts the
	// access tokens of Meta in the database.
	TokenEncryptionKey string
}

// Load reads the configuration through getenv (os.Getenv in production).
// Unset variables take their defaults; DATABASE_URL and PUBLIC_ORIGIN are
// required. Every problem found is reported in the returned error, each one
// naming its variable.
func Load(getenv func(string) string) (Config, error) {
	get := func(name, def string) string {
		if v := getenv(name); v != "" {
			return v
		}
		return def
	}
	cfg := Config{
		Env:                   get("ENV", "development"),
		HTTPAddr:              get("HTTP_ADDR", ":8080"),
		ReceptorAddr:          get("RECEPTOR_ADDR", ":8081"),
		WorkersAddr:           get("WORKERS_ADDR", ":8082"),
		DatabaseURL:           getenv("DATABASE_URL"),
		MigrationsDatabaseURL: getenv("MIGRATIONS_DATABASE_URL"),
		DefaultTimezone:       get("DEFAULT_TIMEZONE", "America/Lima"),
		PublicOrigin:          getenv("PUBLIC_ORIGIN"),
		SMTPAddr:              get("SMTP_ADDR", "localhost:1025"),
		MailFrom:              get("MAIL_FROM", "no-responder@localhost"),

		MetaWebhookVerifyToken: getenv("META_WEBHOOK_VERIFY_TOKEN"),
		MetaAppSecret:          getenv("META_APP_SECRET"),
		MetaAppID:              getenv("META_APP_ID"),
		MetaConfigID:           getenv("META_CONFIG_ID"),
		MetaGraphURL:           getenv("META_GRAPH_URL"),
		MetaGraphVersion:       getenv("META_GRAPH_VERSION"),
		TokenEncryptionKey:     getenv("TOKEN_ENCRYPTION_KEY"),
	}

	var errs []error
	if !slices.Contains(envs, cfg.Env) {
		errs = append(errs, fmt.Errorf("ENV %q no es válido: usa %s", cfg.Env, strings.Join(envs, ", ")))
	}
	if cfg.DatabaseURL == "" {
		errs = append(errs, missing("DATABASE_URL"))
	}
	if cfg.PublicOrigin == "" {
		errs = append(errs, missing("PUBLIC_ORIGIN"))
	} else if err := checkOrigin(cfg.PublicOrigin); err != nil {
		errs = append(errs, fmt.Errorf("PUBLIC_ORIGIN %q no es válido: %w", cfg.PublicOrigin, err))
	}
	if _, err := time.LoadLocation(cfg.DefaultTimezone); err != nil {
		errs = append(errs, fmt.Errorf("DEFAULT_TIMEZONE %q no es una zona horaria válida: %w", cfg.DefaultTimezone, err))
	}

	ttl := get("SESSION_TTL", "720h")
	d, err := time.ParseDuration(ttl)
	switch {
	case err != nil:
		errs = append(errs, fmt.Errorf("SESSION_TTL %q no es una duración válida (ejemplo: 720h): %w", ttl, err))
	case d <= 0:
		errs = append(errs, fmt.Errorf("SESSION_TTL %q debe ser mayor que cero", ttl))
	default:
		cfg.SessionTTL = d
	}

	secure := get("COOKIE_SECURE", "true")
	b, err := strconv.ParseBool(secure)
	if err != nil {
		errs = append(errs, fmt.Errorf("COOKIE_SECURE %q debe ser true o false", secure))
	}
	cfg.CookieSecure = b

	if len(errs) > 0 {
		return Config{}, fmt.Errorf("configuración inválida: %w", errors.Join(errs...))
	}
	return cfg, nil
}

// RequireMetaWebhooks reports, naming each one, the variables the Meta
// webhooks need that are missing. Load leaves them optional because only
// the processes that talk to Meta need them.
func (c Config) RequireMetaWebhooks() error {
	var errs []error
	if c.MetaWebhookVerifyToken == "" {
		errs = append(errs, missing("META_WEBHOOK_VERIFY_TOKEN"))
	}
	if c.MetaAppSecret == "" {
		errs = append(errs, missing("META_APP_SECRET"))
	}
	if len(errs) > 0 {
		return fmt.Errorf("configuración inválida: %w", errors.Join(errs...))
	}
	return nil
}

// RequireMetaConnect reports, naming each one, the variables the WhatsApp
// connection needs that are missing or invalid: the Meta app and the 32-byte
// key, in base64, that encrypts the access tokens.
func (c Config) RequireMetaConnect() error {
	var errs []error
	for _, v := range []struct{ name, value string }{
		{"META_APP_ID", c.MetaAppID},
		{"META_CONFIG_ID", c.MetaConfigID},
		{"META_APP_SECRET", c.MetaAppSecret},
	} {
		if v.value == "" {
			errs = append(errs, missing(v.name))
		}
	}
	if c.TokenEncryptionKey == "" {
		errs = append(errs, missing("TOKEN_ENCRYPTION_KEY"))
	} else if key, err := base64.StdEncoding.DecodeString(c.TokenEncryptionKey); err != nil || len(key) != tokenKeySize {
		errs = append(errs, fmt.Errorf("TOKEN_ENCRYPTION_KEY debe ser %d bytes en base64 (genera una con: openssl rand -base64 32)", tokenKeySize))
	}
	if len(errs) > 0 {
		return fmt.Errorf("configuración inválida: %w", errors.Join(errs...))
	}
	return nil
}

// tokenKeySize is the size of the AES-256 key of TOKEN_ENCRYPTION_KEY.
const tokenKeySize = 32

func missing(name string) error {
	return fmt.Errorf("falta la variable de entorno %s", name)
}

// checkOrigin accepts an origin written exactly as browsers send it in the
// Origin header, so the comparison with that header can be a plain string
// equality: lowercase scheme://host[:port], with no default port and nothing
// after the host.
func checkOrigin(origin string) error {
	u, err := url.Parse(origin)
	if err != nil {
		return err
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return errors.New("debe empezar con http:// o https://")
	}
	if u.Host == "" || origin != u.Scheme+"://"+strings.ToLower(u.Host) {
		return errors.New("debe tener la forma esquema://host[:puerto] en minúsculas, sin ruta, barra final ni nada más")
	}
	if strings.HasSuffix(u.Host, ":") {
		return errors.New(`termina en ":" sin puerto`)
	}
	if (u.Scheme == "http" && u.Port() == "80") || (u.Scheme == "https" && u.Port() == "443") {
		return fmt.Errorf("no debe incluir el puerto por defecto %s: el navegador lo omite", u.Port())
	}
	return nil
}
