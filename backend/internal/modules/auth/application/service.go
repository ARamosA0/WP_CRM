// Package application holds the auth use cases: sign-up, login, sessions
// and password recovery. It reaches users and organizations only through
// the ports in ports.go, which cmd/api connects.
package application

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/ARamosA0/WP_CRM/backend/internal/modules/auth/domain"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/apperr"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/authctx"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/notifications"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/tx"
)

const (
	// maxFailedLogins failures for one email within loginWindow block it.
	maxFailedLogins = 5
	loginWindow     = 15 * time.Minute
	// maxEmailLen is the longest email the users module accepts, in bytes.
	maxEmailLen = 254
	// resetTTL is how long a password reset link works.
	resetTTL = time.Hour
	// roleOwner is the role of whoever signs the business up.
	roleOwner = "owner"
)

// unknownUserHash is a valid argon2id hash, with the same parameters as real
// ones, that no password matches. Login verifies against it when the email
// is unknown, so the response time does not tell which emails have an
// account.
const unknownUserHash = "$argon2id$v=19$m=65536,t=2,p=2$AAAAAAAAAAAAAAAAAAAAAA$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"

// Deps are the Service's collaborators.
type Deps struct {
	Users        UserPort
	Orgs         OrganizationPort
	OrgReader    OrganizationReader
	Hasher       Hasher
	Sessions     SessionStore
	Attempts     AttemptStore
	Resets       ResetStore
	Mailer       notifications.Mailer
	Tx           tx.Runner
	Now          func() time.Time
	SessionTTL   time.Duration
	PublicOrigin string
}

// Service runs the auth use cases.
type Service struct {
	d Deps
}

// NewService returns a Service.
func NewService(deps Deps) *Service {
	return &Service{d: deps}
}

// SignUpInput is what SignUp needs. An empty Timezone means America/Lima.
type SignUpInput struct {
	BusinessName, BusinessType, Timezone, OwnerName, Email, Password string
}

// Session is an open session. RawToken is the only copy of the token: the
// database keeps its hash.
type Session struct {
	RawToken  string
	ExpiresAt time.Time
	Principal authctx.Principal
}

// SignUp creates a business with its owner and opens a session for them,
// all in one transaction: if anything fails, nothing is left behind. A
// taken email is auth.email_taken.
func (s *Service) SignUp(ctx context.Context, in SignUpInput) (Session, error) {
	if err := domain.ValidatePassword(in.Password); err != nil {
		return Session{}, err
	}
	hash, err := s.d.Hasher.Hash(in.Password)
	if err != nil {
		return Session{}, err
	}
	orgID := uuid.New()
	var sess Session
	err = s.d.Tx.InOrgTx(ctx, orgID, func(ctx context.Context) error {
		u, err := s.d.Users.Create(ctx, in.Email, in.OwnerName, hash)
		if hasCode(err, "user.email_taken") {
			return apperr.Conflict("auth.email_taken", "Ya existe una cuenta con ese correo.")
		}
		if err != nil {
			return err
		}
		if err := s.d.Orgs.Create(ctx, orgID, in.BusinessName, in.BusinessType, in.Timezone, u.ID); err != nil {
			return err
		}
		sess, err = s.openSession(ctx, authctx.Principal{UserID: u.ID, OrganizationID: orgID, Role: roleOwner})
		return err
	})
	if err != nil {
		return Session{}, err
	}
	return sess, nil
}

// Login opens a session for the user with email and password, in their
// first business. An unknown email and a wrong password are the same
// auth.invalid_credentials. After 5 failures for an email within 15
// minutes, it answers auth.too_many_attempts without checking the password,
// also when the logins arrive at the same time.
func (s *Service) Login(ctx context.Context, email, password string) (Session, error) {
	key, storable := attemptKey(email)
	if !storable {
		// Too long or not text: no account has this email, and it does not
		// fit the attempts table. Same answer and cost as an unknown email.
		if _, err := s.d.Hasher.Verify(password, unknownUserHash); err != nil {
			return Session{}, err
		}
		return Session{}, errInvalidCredentials()
	}

	// The attempt is reserved before the password is checked, so concurrent
	// logins count each other: at most 5 passwords per email and window are
	// ever checked. A failed login keeps it as its record.
	now := s.d.Now()
	attempt, reserved, err := s.d.Attempts.Reserve(ctx, key, now, now.Add(-loginWindow), maxFailedLogins)
	if err != nil {
		return Session{}, err
	}
	if !reserved {
		return Session{}, apperr.RateLimited("auth.too_many_attempts",
			"Demasiados intentos fallidos. Espera 15 minutos e inténtalo de nuevo.")
	}

	u, err := s.d.Users.GetByEmail(ctx, email)
	hash := u.PasswordHash
	switch k := apperr.KindOf(err); {
	case err == nil:
	case k == apperr.KindNotFound || k == apperr.KindInvalid:
		hash = unknownUserHash
	default:
		// Not the caller's fault: it does not count as an attempt.
		return Session{}, errors.Join(err, s.d.Attempts.Release(ctx, attempt))
	}
	ok, verr := s.d.Hasher.Verify(password, hash)
	if verr != nil {
		return Session{}, errors.Join(verr, s.d.Attempts.Release(ctx, attempt))
	}
	if err != nil || !ok {
		return Session{}, errInvalidCredentials()
	}

	if err := s.d.Attempts.Clear(ctx, key); err != nil {
		return Session{}, err
	}
	ms, err := s.d.Orgs.MembershipsOfUser(ctx, u.ID)
	if err != nil {
		return Session{}, err
	}
	if len(ms) == 0 {
		return Session{}, errInvalidCredentials()
	}
	return s.openSession(ctx, authctx.Principal{UserID: u.ID, OrganizationID: ms[0].OrganizationID, Role: ms[0].Role})
}

// Logout closes the session of rawToken. An unknown or malformed token is
// not an error.
func (s *Service) Logout(ctx context.Context, rawToken string) error {
	hash, ok := domain.HashToken(rawToken)
	if !ok {
		return nil
	}
	return s.d.Sessions.Delete(ctx, hash)
}

// Authenticate returns who holds rawToken. A malformed, unknown or expired
// token, or a user no longer in the session's business, is auth.required.
// The role is read now, so a change applies to open sessions.
func (s *Service) Authenticate(ctx context.Context, rawToken string) (authctx.Principal, error) {
	hash, ok := domain.HashToken(rawToken)
	if !ok {
		return authctx.Principal{}, errAuthRequired()
	}
	st, found, err := s.d.Sessions.Get(ctx, hash)
	if err != nil {
		return authctx.Principal{}, err
	}
	if !found || !s.d.Now().Before(st.ExpiresAt) {
		return authctx.Principal{}, errAuthRequired()
	}
	ms, err := s.d.Orgs.MembershipsOfUser(ctx, st.UserID)
	if err != nil {
		return authctx.Principal{}, err
	}
	for _, m := range ms {
		if m.OrganizationID == st.OrganizationID {
			return authctx.Principal{UserID: st.UserID, OrganizationID: st.OrganizationID, Role: m.Role}, nil
		}
	}
	return authctx.Principal{}, errAuthRequired()
}

// RequestPasswordReset mails the user with email a link that sets a new
// password, valid for 1 hour. An unknown or malformed email is not an
// error and sends nothing, so the answer does not tell which emails exist.
func (s *Service) RequestPasswordReset(ctx context.Context, email string) error {
	u, err := s.d.Users.GetByEmail(ctx, email)
	if k := apperr.KindOf(err); err != nil && (k == apperr.KindNotFound || k == apperr.KindInvalid) {
		return nil
	}
	if err != nil {
		return err
	}
	raw, hash, err := domain.NewToken()
	if err != nil {
		return err
	}
	if err := s.d.Resets.Create(ctx, hash, u.ID, s.d.Now().Add(resetTTL)); err != nil {
		return err
	}
	link := s.d.PublicOrigin + "/restablecer?token=" + raw
	return s.d.Mailer.Send(ctx, u.Email, "Restablece tu contraseña",
		"Hola "+u.Name+":\n\n"+
			"Recibimos un pedido para cambiar la contraseña de tu cuenta. "+
			"Para elegir una nueva, abre este enlace. Funciona una sola vez y durante 1 hora:\n\n"+
			link+"\n\n"+
			"Si no lo pediste, ignora este correo: tu contraseña no cambia.\n")
}

// ResetPassword sets newPassword for the user of a reset token and closes
// all their sessions, in one transaction. The token works once; an
// unknown, used or expired token is auth.reset_invalid. A password that
// fails ValidatePassword leaves the token unused.
func (s *Service) ResetPassword(ctx context.Context, rawToken, newPassword string) error {
	if err := domain.ValidatePassword(newPassword); err != nil {
		return err
	}
	tokenHash, ok := domain.HashToken(rawToken)
	if !ok {
		return errResetInvalid()
	}
	hash, err := s.d.Hasher.Hash(newPassword)
	if err != nil {
		return err
	}
	return s.d.Tx.InTx(ctx, func(ctx context.Context) error {
		userID, ok, err := s.d.Resets.Consume(ctx, tokenHash, s.d.Now())
		if err != nil {
			return err
		}
		if !ok {
			return errResetInvalid()
		}
		if err := s.d.Users.SetPasswordHash(ctx, userID, hash); err != nil {
			return err
		}
		if err := s.d.Sessions.DeleteAllOfUser(ctx, userID); err != nil {
			return err
		}
		u, err := s.d.Users.GetByID(ctx, userID)
		if err != nil {
			return err
		}
		key, _ := attemptKey(u.Email)
		return s.d.Attempts.Clear(ctx, key)
	})
}

// Profile is who holds a session: the user (never with its password hash),
// the business and the role in it.
type Profile struct {
	User         UserRef
	Organization OrganizationRef
	Role         string
}

// Profile returns the user and business of p, with p's role. The password
// hash never leaves the service.
func (s *Service) Profile(ctx context.Context, p authctx.Principal) (Profile, error) {
	u, err := s.d.Users.GetByID(ctx, p.UserID)
	if err != nil {
		return Profile{}, err
	}
	org, err := s.d.OrgReader.Get(ctx, p.OrganizationID)
	if err != nil {
		return Profile{}, err
	}
	u.PasswordHash = ""
	return Profile{User: u, Organization: org, Role: p.Role}, nil
}

// openSession stores a new session for p and returns its token.
func (s *Service) openSession(ctx context.Context, p authctx.Principal) (Session, error) {
	raw, hash, err := domain.NewToken()
	if err != nil {
		return Session{}, err
	}
	now := s.d.Now()
	expires := now.Add(s.d.SessionTTL)
	if err := s.d.Sessions.Create(ctx, domain.StoredSession{
		TokenHash: hash, UserID: p.UserID, OrganizationID: p.OrganizationID, ExpiresAt: expires, CreatedAt: now,
	}); err != nil {
		return Session{}, err
	}
	return Session{RawToken: raw, ExpiresAt: expires, Principal: p}, nil
}

// attemptKey is the rate limit key of an email: trimmed and lower-cased,
// so that variants of one address share the limit.
//
// storable is false when the key cannot be an email (longer than 254
// bytes, invalid UTF-8 or with NUL), which PostgreSQL text and the index on
// login_attempts would reject.
func attemptKey(email string) (key string, storable bool) {
	key = strings.ToLower(strings.TrimSpace(email))
	return key, len(key) <= maxEmailLen && utf8.ValidString(key) && !strings.ContainsRune(key, 0)
}

func hasCode(err error, code string) bool {
	ae, ok := errors.AsType[*apperr.Error](err)
	return ok && ae != nil && ae.Code == code
}

func errInvalidCredentials() error {
	return apperr.Unauthorized("auth.invalid_credentials", "El correo o la contraseña no son correctos.")
}

func errAuthRequired() error {
	return apperr.Unauthorized("auth.required", "Inicia sesión para continuar.")
}

func errResetInvalid() error {
	return apperr.Invalid("auth.reset_invalid", "El enlace para cambiar la contraseña no es válido o ya venció.")
}
