package main

import (
	"cmp"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	authapp "github.com/ARamosA0/WP_CRM/backend/internal/modules/auth/application"
	authdelivery "github.com/ARamosA0/WP_CRM/backend/internal/modules/auth/delivery"
	authinfra "github.com/ARamosA0/WP_CRM/backend/internal/modules/auth/infrastructure"
	channelsapp "github.com/ARamosA0/WP_CRM/backend/internal/modules/channels/application"
	channelsdelivery "github.com/ARamosA0/WP_CRM/backend/internal/modules/channels/delivery"
	channelsdomain "github.com/ARamosA0/WP_CRM/backend/internal/modules/channels/domain"
	channelsinfra "github.com/ARamosA0/WP_CRM/backend/internal/modules/channels/infrastructure"
	convapp "github.com/ARamosA0/WP_CRM/backend/internal/modules/conversations/application"
	convdelivery "github.com/ARamosA0/WP_CRM/backend/internal/modules/conversations/delivery"
	convinfra "github.com/ARamosA0/WP_CRM/backend/internal/modules/conversations/infrastructure"
	orgsapp "github.com/ARamosA0/WP_CRM/backend/internal/modules/organizations/application"
	orgsdelivery "github.com/ARamosA0/WP_CRM/backend/internal/modules/organizations/delivery"
	orgsinfra "github.com/ARamosA0/WP_CRM/backend/internal/modules/organizations/infrastructure"
	usersapp "github.com/ARamosA0/WP_CRM/backend/internal/modules/users/application"
	usersdomain "github.com/ARamosA0/WP_CRM/backend/internal/modules/users/domain"
	usersinfra "github.com/ARamosA0/WP_CRM/backend/internal/modules/users/infrastructure"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/config"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/database"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/eventbus"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/httpserver"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/secrets"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/notifications"
)

// newAPI returns the API's handler: the routes of newServer, with every
// /api/ path behind RequireSameOrigin.
func newAPI(cfg config.Config, pool *pgxpool.Pool, mailer notifications.Mailer, logger *slog.Logger, now func() time.Time) http.Handler {
	routes := newServer(cfg, pool, mailer, logger, now).Handler()
	mux := http.NewServeMux()
	mux.Handle("/api/", authdelivery.RequireSameOrigin(cfg.PublicOrigin)(routes))
	mux.Handle("/", routes)
	return mux
}

// newServer composes the modules over pool and registers their routes.
// Every route except signup, login and password reset needs a session.
// Building it touches no database, so the contract test can list its
// routes without one.
func newServer(cfg config.Config, pool *pgxpool.Pool, mailer notifications.Mailer, logger *slog.Logger, now func() time.Time) *httpserver.Server {
	m := database.NewTxManager(pool)
	users := usersapp.NewService(usersinfra.NewPostgresRepository(m), m, now)
	orgs := orgsapp.NewService(orgsinfra.NewPostgresRepository(m), m, eventbus.NewPublisher(m), now)
	auth := authapp.NewService(authapp.Deps{
		Users:        userPort{users},
		Orgs:         orgPort{orgs},
		OrgReader:    orgReader{orgs},
		Hasher:       authinfra.NewArgon2Hasher(),
		Sessions:     authinfra.NewPostgresSessions(m),
		Attempts:     authinfra.NewPostgresAttempts(m),
		Resets:       authinfra.NewPostgresResets(m),
		Mailer:       mailer,
		Tx:           m,
		Now:          now,
		SessionTTL:   cfg.SessionTTL,
		PublicOrigin: cfg.PublicOrigin,
	})

	srv := httpserver.New(logger)
	authdelivery.Register(srv, auth, authdelivery.CookieConfig{Secure: cfg.CookieSecure, TTL: cfg.SessionTTL})
	orgsdelivery.Register(srv, orgs, authdelivery.RequireSession(auth))
	connection := channelsapp.NewConnectionService(channelsapp.ConnectionDeps{
		Numbers: channelsinfra.NewPostgresNumbers(m),
		Graph:   channelsinfra.NewMetaGraph(cfg.MetaGraphURL, cfg.MetaGraphVersion, cfg.MetaAppID, cfg.MetaAppSecret),
		Sealer:  newTokenSealer(cfg.TokenEncryptionKey),
		Tx:      m,
		Now:     now,
	})
	conversations := convapp.NewService(convinfra.NewPostgresRepository(m), m, now)
	convdelivery.Register(srv, conversations, authdelivery.RequireSession(auth))
	channelsdelivery.Register(srv, connection, channelsdelivery.Setup{
		AppID:        cfg.MetaAppID,
		ConfigID:     cfg.MetaConfigID,
		GraphVersion: cmp.Or(cfg.MetaGraphVersion, channelsinfra.DefaultGraphVersion),
	}, authdelivery.RequireSession(auth))
	return srv
}

// userPort is the users module as auth sees it.
type userPort struct{ s *usersapp.Service }

func userRef(u usersdomain.User) authapp.UserRef {
	return authapp.UserRef{ID: u.ID, Email: u.Email, Name: u.Name, PasswordHash: u.PasswordHash}
}

func (p userPort) Create(ctx context.Context, email, name, hash string) (authapp.UserRef, error) {
	u, err := p.s.Create(ctx, email, name, hash)
	return userRef(u), err
}

func (p userPort) GetByEmail(ctx context.Context, email string) (authapp.UserRef, error) {
	u, err := p.s.GetByEmail(ctx, email)
	return userRef(u), err
}

func (p userPort) GetByID(ctx context.Context, id uuid.UUID) (authapp.UserRef, error) {
	u, err := p.s.GetByID(ctx, id)
	return userRef(u), err
}

func (p userPort) SetPasswordHash(ctx context.Context, id uuid.UUID, hash string) error {
	return p.s.SetPasswordHash(ctx, id, hash)
}

// orgPort is the organizations module as auth sees it.
type orgPort struct{ s *orgsapp.Service }

func (p orgPort) Create(ctx context.Context, id uuid.UUID, name, businessType, timezone string, owner uuid.UUID) error {
	_, err := p.s.CreateOrganization(ctx, orgsapp.CreateInput{
		ID: id, Name: name, BusinessType: businessType, Timezone: timezone, OwnerUserID: owner,
	})
	return err
}

func (p orgPort) MembershipsOfUser(ctx context.Context, userID uuid.UUID) ([]authapp.MembershipRef, error) {
	ms, err := p.s.MembershipsOfUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]authapp.MembershipRef, 0, len(ms))
	for _, m := range ms {
		out = append(out, authapp.MembershipRef{OrganizationID: m.OrganizationID, Role: string(m.Role)})
	}
	return out, nil
}

// orgReader reads a business for auth's profile.
type orgReader struct{ s *orgsapp.Service }

func (r orgReader) Get(ctx context.Context, id uuid.UUID) (authapp.OrganizationRef, error) {
	o, err := r.s.Get(ctx, id)
	if err != nil {
		return authapp.OrganizationRef{}, err
	}
	return authapp.OrganizationRef{ID: o.ID, Name: o.Name, BusinessType: string(o.BusinessType)}, nil
}

// newTokenSealer returns the cipher of the Meta access tokens for key, the
// base64 of TOKEN_ENCRYPTION_KEY. Building the server must not fail (the
// contract test builds it without one), so a missing or wrong key gives a
// sealer that fails each time it is used; run refuses to start without a
// valid key, so in a running API that never happens.
func newTokenSealer(key string) channelsdomain.TokenSealer {
	raw, err := base64.StdEncoding.DecodeString(key)
	if err != nil {
		return failingSealer{errors.New("TOKEN_ENCRYPTION_KEY no es base64 válido")}
	}
	c, err := secrets.NewCipher(raw)
	if err != nil {
		return failingSealer{fmt.Errorf("TOKEN_ENCRYPTION_KEY: %w", err)}
	}
	return c
}

// failingSealer is the sealer of an API without a valid key.
type failingSealer struct{ err error }

func (s failingSealer) Seal([]byte, uuid.UUID) ([]byte, error) { return nil, s.err }
