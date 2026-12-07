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

-- A webhook names the number, not the business, and RLS hides every number
-- until the business is known. This function is the only way through: it
-- returns the business that connected one number, and nothing else of it,
-- running as its owner (the superuser that runs the migrations).
CREATE FUNCTION channels_number_owner(p_phone_number_id text)
RETURNS uuid
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = public
AS $$
  SELECT n.organization_id FROM channels_whatsapp_numbers n WHERE n.phone_number_id = p_phone_number_id
$$;

REVOKE EXECUTE ON FUNCTION channels_number_owner(text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION channels_number_owner(text) TO app_user;

-- +goose Down
DROP FUNCTION channels_number_owner(text);
DROP TABLE channels_whatsapp_numbers;
