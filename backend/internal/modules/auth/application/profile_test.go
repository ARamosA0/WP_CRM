package application_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/ARamosA0/WP_CRM/backend/internal/modules/auth/application"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/apperr"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/authctx"
)

// Profile is a read of two ports, so these are unit tests over in-memory
// fakes. The fakes answer only by ID and hold crossed decoys (a user stored
// under the business's ID and a business under the user's), so swapping the
// IDs gives a wrong profile instead of a lucky right one.

// profileUsers is a UserPort that only knows GetByID.
type profileUsers struct {
	byID map[uuid.UUID]application.UserRef
	err  error
}

var errNotForProfile = errors.New("profileUsers: Profile solo debe leer con GetByID")

func (f profileUsers) Create(context.Context, string, string, string) (application.UserRef, error) {
	return application.UserRef{}, errNotForProfile
}

func (f profileUsers) GetByEmail(context.Context, string) (application.UserRef, error) {
	return application.UserRef{}, errNotForProfile
}

func (f profileUsers) GetByID(_ context.Context, id uuid.UUID) (application.UserRef, error) {
	if f.err != nil {
		return application.UserRef{}, f.err
	}
	u, ok := f.byID[id]
	if !ok {
		return application.UserRef{}, apperr.NotFound("user.not_found", "No encontramos al usuario.")
	}
	return u, nil
}

func (f profileUsers) SetPasswordHash(context.Context, uuid.UUID, string) error {
	return errNotForProfile
}

// profileOrgs is an OrganizationReader over a map.
type profileOrgs struct {
	byID map[uuid.UUID]application.OrganizationRef
	err  error
}

func (f profileOrgs) Get(_ context.Context, id uuid.UUID) (application.OrganizationRef, error) {
	if f.err != nil {
		return application.OrganizationRef{}, f.err
	}
	o, ok := f.byID[id]
	if !ok {
		return application.OrganizationRef{}, apperr.NotFound("organization.not_found", "No encontramos el negocio.")
	}
	return o, nil
}

// profileTx runs fn at once, in case Profile wants a transaction.
type profileTx struct{}

func (profileTx) InTx(ctx context.Context, fn func(ctx context.Context) error) error { return fn(ctx) }

func (profileTx) InOrgTx(ctx context.Context, _ uuid.UUID, fn func(ctx context.Context) error) error {
	return fn(ctx)
}

type profileFixture struct {
	userID, orgID uuid.UUID
	user          application.UserRef
	org           application.OrganizationRef
	users         profileUsers
	orgs          profileOrgs
}

// The fake hashes only need to be non-empty and distinct.
const (
	hashDeAna      = "$argon2id$hash-de-ana"
	hashDelIntruso = "$argon2id$hash-del-intruso"
)

func newProfileFixture() profileFixture {
	f := profileFixture{userID: uuid.New(), orgID: uuid.New()}
	f.user = application.UserRef{ID: f.userID, Email: "ana@mail.com", Name: "Ana Torres", PasswordHash: hashDeAna}
	f.org = application.OrganizationRef{ID: f.orgID, Name: "Zapatería Lupita", BusinessType: "zapateria"}
	f.users = profileUsers{byID: map[uuid.UUID]application.UserRef{
		f.userID: f.user,
		f.orgID:  {ID: f.orgID, Email: "intruso@mail.com", Name: "Intruso", PasswordHash: hashDelIntruso},
	}}
	f.orgs = profileOrgs{byID: map[uuid.UUID]application.OrganizationRef{
		f.orgID:  f.org,
		f.userID: {ID: f.userID, Name: "Negocio Ajeno", BusinessType: "bodega"},
	}}
	return f
}

func (f profileFixture) service() *application.Service {
	return application.NewService(application.Deps{
		Users:     f.users,
		OrgReader: f.orgs,
		Tx:        profileTx{},
		Now:       func() time.Time { return start },
	})
}

// Catches a profile without the user, the business or the role; one that
// reads the user or the business with the wrong ID; and a role taken from
// anywhere but the principal.
func TestProfile_ReturnsTheUserTheOrganizationAndTheRoleOfThePrincipal(t *testing.T) {
	f := newProfileFixture()
	svc := f.service()
	for _, role := range []string{"owner", "seller"} {
		p := authctx.Principal{UserID: f.userID, OrganizationID: f.orgID, Role: role}
		got, err := svc.Profile(t.Context(), p)
		if err != nil {
			t.Fatalf("Profile(%+v) = %v", p, err)
		}
		wantUser := application.UserRef{ID: f.userID, Email: "ana@mail.com", Name: "Ana Torres"}
		if got.User != wantUser {
			t.Fatalf("Profile(%s).User = %+v, se esperaba %+v", role, got.User, wantUser)
		}
		if got.Organization != f.org {
			t.Fatalf("Profile(%s).Organization = %+v, se esperaba %+v", role, got.Organization, f.org)
		}
		if got.Role != role {
			t.Fatalf("Profile.Role = %q, se esperaba el rol del principal %q", got.Role, role)
		}
	}
}

// The hash is read from UserPort with the rest of the user, so a Profile
// that copies the UserRef as is would hand it to the HTTP layer.
func TestProfile_NeverCarriesThePasswordHash(t *testing.T) {
	f := newProfileFixture()
	got, err := f.service().Profile(t.Context(), authctx.Principal{UserID: f.userID, OrganizationID: f.orgID, Role: "owner"})
	if err != nil {
		t.Fatalf("Profile = %v", err)
	}
	if got.User.ID != f.userID || got.User.Email != f.user.Email {
		t.Fatalf("Profile.User = %+v; se esperaba el usuario %s sin su hash", got.User, f.userID)
	}
	if got.User.PasswordHash != "" {
		t.Fatalf("Profile.User.PasswordHash = %q; el hash nunca debe salir del servicio", got.User.PasswordHash)
	}
}

// Catches an error of the users port that is swallowed (a profile without
// user), wrapped into another code, or turned into a different error.
func TestProfile_UserErrorIsReturnedAsIs(t *testing.T) {
	for _, cause := range []error{
		apperr.NotFound("user.not_found", "No encontramos al usuario."),
		errors.New("la base de datos no responde"),
	} {
		f := newProfileFixture()
		f.users.err = cause
		_, err := f.service().Profile(t.Context(), authctx.Principal{UserID: f.userID, OrganizationID: f.orgID, Role: "owner"})
		if !errors.Is(err, cause) {
			t.Fatalf("con UserPort.GetByID fallando con %v, Profile = %v; se esperaba el mismo error", cause, err)
		}
	}
}

// Same for the organizations reader.
func TestProfile_OrganizationErrorIsReturnedAsIs(t *testing.T) {
	for _, cause := range []error{
		apperr.NotFound("organization.not_found", "No encontramos el negocio."),
		errors.New("la base de datos no responde"),
	} {
		f := newProfileFixture()
		f.orgs.err = cause
		_, err := f.service().Profile(t.Context(), authctx.Principal{UserID: f.userID, OrganizationID: f.orgID, Role: "owner"})
		if !errors.Is(err, cause) {
			t.Fatalf("con OrganizationReader.Get fallando con %v, Profile = %v; se esperaba el mismo error", cause, err)
		}
	}
}
