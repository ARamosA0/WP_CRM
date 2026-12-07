-- Inbox of the Meta webhooks (design §7.1): the receptor stores each signed
-- notification exactly as it came before answering Meta, so nothing is lost
-- if the processing fails later. The receptor does not know yet which
-- business a notification belongs to, so this table, like the outbox, has
-- no organization_id and no RLS.

-- +goose Up
CREATE TABLE channels_meta_webhooks (
  id          bigserial PRIMARY KEY,
  body        bytea NOT NULL,
  received_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE channels_meta_webhooks;
