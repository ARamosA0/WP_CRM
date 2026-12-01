-- Event bus on PostgreSQL (design §7.3): the outbox where publishers write
-- inside their own transaction, and one delivery per event and subscribed
-- handler. Platform tables: no organization_id, no RLS.

-- +goose Up
CREATE TABLE outbox_events (
  seq             bigserial PRIMARY KEY,
  id              uuid NOT NULL UNIQUE,
  type            text NOT NULL,
  organization_id uuid NULL,
  partition_key   text NOT NULL DEFAULT '',
  occurred_at     timestamptz NOT NULL,
  payload         jsonb NOT NULL,
  fanned_out_at   timestamptz NULL
);

CREATE INDEX outbox_events_not_fanned_out ON outbox_events (seq) WHERE fanned_out_at IS NULL;

CREATE TABLE event_deliveries (
  id              bigserial PRIMARY KEY,
  event_seq       bigint NOT NULL REFERENCES outbox_events (seq),
  handler         text NOT NULL,
  partition_key   text NOT NULL,
  status          text NOT NULL CHECK (status IN ('pending', 'processing', 'done', 'dead')),
  attempts        int NOT NULL DEFAULT 0,
  next_attempt_at timestamptz NOT NULL,
  locked_until    timestamptz NULL,
  last_error      text NULL,
  UNIQUE (event_seq, handler)
);

-- Deliveries still to run, in event order.
CREATE INDEX event_deliveries_open ON event_deliveries (event_seq) WHERE status IN ('pending', 'processing');
-- The ordering check: an earlier open delivery of the same handler and key.
CREATE INDEX event_deliveries_open_partition ON event_deliveries (handler, partition_key, event_seq)
  WHERE status IN ('pending', 'processing') AND partition_key <> '';

-- +goose Down
DROP TABLE event_deliveries;
DROP TABLE outbox_events;
