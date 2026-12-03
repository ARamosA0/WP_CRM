-- Users and the auth tables: sessions, login attempts and password resets
-- (design §7.4, §8). Global tables without RLS: only their module touches
-- them.

-- +goose Up
CREATE TABLE users (
  id            uuid PRIMARY KEY,
  email         text NOT NULL,
  name          text NOT NULL,
  password_hash text NOT NULL,
  created_at    timestamptz NOT NULL
);

CREATE UNIQUE INDEX users_email_unique ON users (lower(email));

-- Only the SHA-256 of a session token is stored, never the token.
CREATE TABLE sessions (
  token_hash      bytea PRIMARY KEY,
  user_id         uuid NOT NULL REFERENCES users (id),
  organization_id uuid NOT NULL REFERENCES organizations (id),
  expires_at      timestamptz NOT NULL,
  created_at      timestamptz NOT NULL
);

CREATE INDEX sessions_user ON sessions (user_id);

-- Failed logins, keyed by the normalized email, for the rate limit.
CREATE TABLE login_attempts (
  email        text NOT NULL,
  attempted_at timestamptz NOT NULL
);

CREATE INDEX login_attempts_email ON login_attempts (email, attempted_at);

CREATE TABLE password_resets (
  token_hash bytea PRIMARY KEY,
  user_id    uuid NOT NULL REFERENCES users (id),
  expires_at timestamptz NOT NULL,
  used_at    timestamptz NULL
);

-- +goose Down
DROP TABLE password_resets;
DROP TABLE login_attempts;
DROP TABLE sessions;
DROP TABLE users;
