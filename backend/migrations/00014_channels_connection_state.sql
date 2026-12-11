-- State of the connection of each number (Phase 1, story 7). Meta reports
-- through account_update when it disconnects a number and when the business
-- connects it again, and through smb_message_echoes each message the
-- business sends from the phone: WhatsApp Business disconnects a number
-- whose app goes about 14 days without being opened, and those messages
-- are the only sign NIMBRA has that it is opened.

-- +goose Up
ALTER TABLE channels_whatsapp_numbers
  -- When Meta disconnected the number; NULL while it is connected.
  ADD COLUMN disconnected_at   timestamptz,
  -- Why, as Meta says it (PRIMARY_INACTIVITY, ACCOUNT_OFFBOARDED…).
  ADD COLUMN disconnect_reason text,
  -- Time of the newest report of Meta applied: Meta does not keep the
  -- order of its webhooks, and an older report must not undo a newer one.
  ADD COLUMN state_reported_at timestamptz,
  -- When Meta last reported the account connected again.
  ADD COLUMN reconnected_at    timestamptz,
  -- When the phone last sent a message.
  ADD COLUMN last_echo_at      timestamptz,
  ADD CONSTRAINT channels_whatsapp_numbers_disconnect_reason
    CHECK ((disconnected_at IS NULL) = (disconnect_reason IS NULL));

-- account_update names the WhatsApp Business Account, not the number. Like
-- channels_number_owner, this is the only way through RLS: it returns the
-- businesses that connected a number of the account, and nothing else.
CREATE FUNCTION channels_account_owners(p_waba_id text)
RETURNS SETOF uuid
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = public
AS $$
  SELECT n.organization_id FROM channels_whatsapp_numbers n WHERE n.waba_id = p_waba_id
$$;

REVOKE EXECUTE ON FUNCTION channels_account_owners(text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION channels_account_owners(text) TO app_user;

-- +goose Down
DROP FUNCTION channels_account_owners(text);
ALTER TABLE channels_whatsapp_numbers
  DROP CONSTRAINT channels_whatsapp_numbers_disconnect_reason,
  DROP COLUMN last_echo_at,
  DROP COLUMN reconnected_at,
  DROP COLUMN state_reported_at,
  DROP COLUMN disconnect_reason,
  DROP COLUMN disconnected_at;
