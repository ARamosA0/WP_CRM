-- The WhatsApp number each business connected through Embedded Signup
-- (Phase 1, story 2). One number per business; a number belongs to one
-- business only. The access token of Meta is kept encrypted with
-- AES-256-GCM, bound to the business (internal/platform/secrets).

-- +goose Up
CREATE TABLE channels_whatsapp_numbers (
  organization_id      uuid PRIMARY KEY REFERENCES organizations (id),
  waba_id              text NOT NULL,
  phone_number_id      text NOT NULL UNIQUE,
  display_phone_number text NOT NULL,
  verified_name        text NOT NULL,
  access_token         bytea NOT NULL,
  connected_at         timestamptz NOT NULL
);

SELECT app_enable_tenant_rls('channels_whatsapp_numbers');

-- +goose Down
DROP TABLE channels_whatsapp_numbers;
