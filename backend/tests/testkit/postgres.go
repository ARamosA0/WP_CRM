// Package testkit provides helpers shared by the integration tests.
package testkit

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/ARamosA0/WP_CRM/backend/internal/platform/database"
)

// DB is a fresh, fully migrated database reserved for one test.
type DB struct {
	// Owner connects as the role that ran the migrations and owns the tables
	// (a superuser: use it to prepare data, never to check RLS).
	Owner *pgxpool.Pool
	// App connects as app_login, a member of app_user: no superuser and no
	// BYPASSRLS, like the application in production.
	App *pgxpool.Pool
	// OwnerURL and AppURL are the connection URLs of Owner and App.
	OwnerURL string
	AppURL   string
}

const (
	image = "postgres:18-alpine"
	// The container is ephemeral and holds only test data, so fixed
	// credentials are fine.
	ownerUser   = "postgres"
	ownerPass   = "postgres"
	appUser     = "app_login"
	appPass     = "app_login"
	templateDB  = "wacrm_template"
	startupTime = 3 * time.Minute
	// maxConnections is the server limit, shared by every test of the
	// process; poolMaxConns caps each of the two pools of a test, so about
	// fifteen tests can hold their pools full at once.
	maxConnections = 300
	poolMaxConns   = 10
)

// server is the PostgreSQL container shared by every test of the process.
type server struct {
	// base is the owner URL of the maintenance database; per-database URLs
	// are derived from it.
	base *url.URL
	// admin runs CREATE and DROP DATABASE.
	admin *pgxpool.Pool
}

var (
	startOnce sync.Once
	shared    *server
	errStart  error
	// createMu serializes CREATE DATABASE ... TEMPLATE between parallel tests,
	// so they never race on copying the template. Each copy takes
	// milliseconds.
	createMu sync.Mutex
	dbSeq    atomic.Int64
)

// NewPostgres returns a new database for t, copied from a migrated template
// and dropped when t ends. The first call of the process starts a
// postgres:18-alpine container (Docker must be running), migrates the
// template database and creates the app_login role; Ryuk removes the
// container when the process exits.
//
// Under -short the test is skipped, since it needs Docker.
func NewPostgres(t *testing.T) *DB {
	t.Helper()
	if testing.Short() {
		t.Skip("integración: requiere Docker; se omite con -short")
	}
	startOnce.Do(func() { shared, errStart = start() })
	if errStart != nil {
		t.Fatalf("testkit: no se pudo preparar PostgreSQL: %v", errStart)
	}
	return shared.newDB(t)
}

func (s *server) newDB(t *testing.T) *DB {
	t.Helper()
	ctx := t.Context()
	name := fmt.Sprintf("test_%d", dbSeq.Add(1))
	ident := pgx.Identifier{name}.Sanitize()

	createMu.Lock()
	_, err := s.admin.Exec(ctx, "CREATE DATABASE "+ident+" TEMPLATE "+pgx.Identifier{templateDB}.Sanitize())
	createMu.Unlock()
	if err != nil {
		t.Fatalf("testkit: crear la base %s: %v", name, err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if _, err := s.admin.Exec(ctx, "DROP DATABASE IF EXISTS "+ident+" WITH (FORCE)"); err != nil {
			t.Errorf("testkit: borrar la base %s: %v", name, err)
		}
	})

	db := &DB{
		OwnerURL: s.url(ownerUser, ownerPass, name),
		AppURL:   s.url(appUser, appPass, name),
	}
	if db.Owner, err = database.Open(ctx, capPool(db.OwnerURL)); err != nil {
		t.Fatalf("testkit: conectar como dueño: %v", err)
	}
	t.Cleanup(db.Owner.Close)
	if db.App, err = database.Open(ctx, capPool(db.AppURL)); err != nil {
		t.Fatalf("testkit: conectar como app_login: %v", err)
	}
	t.Cleanup(db.App.Close)
	return db
}

func (s *server) url(user, pass, dbname string) string {
	u := *s.base
	u.User = url.UserPassword(user, pass)
	u.Path = "/" + dbname
	return u.String()
}

// capPool adds the per-test pool limit to a URL. It goes only in the URL
// given to pgxpool: DB.OwnerURL also feeds database.Migrate, whose plain pgx
// connection would send pool_max_conns to the server as an unknown setting.
func capPool(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw // database.Open reports the error.
	}
	q := u.Query()
	q.Set("pool_max_conns", strconv.Itoa(poolMaxConns))
	u.RawQuery = q.Encode()
	return u.String()
}

// start runs once per process. A panic inside testcontainers (for example,
// when it cannot find a Docker host) is turned into an error, so every test
// fails with a clear message instead of crashing the binary.
func start() (s *server, err error) {
	defer func() {
		if r := recover(); r != nil {
			s, err = nil, fmt.Errorf("pánico al iniciar el contenedor (¿Docker está en ejecución?): %v", r)
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), startupTime)
	defer cancel()

	ctr, err := postgres.Run(ctx, image,
		postgres.WithDatabase("postgres"),
		postgres.WithUsername(ownerUser),
		postgres.WithPassword(ownerPass),
		postgres.BasicWaitStrategies(),
		testcontainers.WithCmdArgs("-c", "max_connections="+strconv.Itoa(maxConnections)),
	)
	if err != nil {
		return nil, fmt.Errorf("iniciar el contenedor %s (¿Docker está en ejecución?): %w", image, err)
	}
	raw, err := ctr.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		return nil, fmt.Errorf("obtener la URL del contenedor: %w", err)
	}
	base, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("leer la URL del contenedor: %w", err)
	}
	s = &server{base: base}
	if s.admin, err = database.Open(ctx, s.url(ownerUser, ownerPass, "postgres")); err != nil {
		return nil, err
	}

	if _, err := s.admin.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{templateDB}.Sanitize()); err != nil {
		return nil, fmt.Errorf("crear la base plantilla: %w", err)
	}
	// Migrate opens and closes its own connections, so nobody is connected to
	// the template afterwards and CREATE DATABASE ... TEMPLATE can copy it.
	if err := database.Migrate(ctx, s.url(ownerUser, ownerPass, templateDB)); err != nil {
		return nil, fmt.Errorf("migrar la base plantilla: %w", err)
	}
	// app_user (created by the migrations) is a cluster-wide role, like
	// app_login, so this runs once for every database of the container.
	for _, q := range []string{
		"CREATE ROLE " + appUser + " LOGIN PASSWORD '" + appPass + "'",
		"GRANT app_user TO " + appUser,
	} {
		if _, err := s.admin.Exec(ctx, q); err != nil {
			return nil, fmt.Errorf("crear el rol %s: %w", appUser, err)
		}
	}
	return s, nil
}
