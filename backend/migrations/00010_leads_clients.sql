-- Clients of each business (Phase 1, story 2): whoever writes to its
-- WhatsApp becomes one. WhatsApp identifies a person per business with the
-- BSUID, and may not share the phone, so the phone is optional.

-- +goose Up
CREATE TABLE leads_clients (
  id              uuid PRIMARY KEY,
  organization_id uuid NOT NULL REFERENCES organizations (id),
  whatsapp_id     text NOT NULL,
  phone           text NULL,
  profile_name    text NOT NULL DEFAULT '',
  created_at      timestamptz NOT NULL,
  UNIQUE (organization_id, whatsapp_id)
);

SELECT app_enable_tenant_rls('leads_clients');

-- +goose Down
DROP TABLE leads_clients;
