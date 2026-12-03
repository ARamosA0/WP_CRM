-- Scheduled and periodic jobs on PostgreSQL (design §7.3). Platform tables:
-- no organization_id policy, no RLS.

-- +goose Up
CREATE TABLE scheduled_jobs (
  id              bigserial PRIMARY KEY,
  kind            text NOT NULL,
  organization_id uuid NULL,
  run_at          timestamptz NOT NULL,
  payload         jsonb NOT NULL,
  dedupe_key      text NULL,
  status          text NOT NULL CHECK (status IN ('pending', 'processing', 'done', 'dead', 'canceled')),
  attempts        int NOT NULL DEFAULT 0,
  next_attempt_at timestamptz NOT NULL,
  locked_until    timestamptz NULL,
  last_error      text NULL
);

-- At most one pending job per key: scheduling it again is a no-op.
CREATE UNIQUE INDEX scheduled_jobs_pending_dedupe ON scheduled_jobs (dedupe_key) WHERE status = 'pending';
-- Jobs still to run, by due time.
CREATE INDEX scheduled_jobs_open ON scheduled_jobs (next_attempt_at) WHERE status IN ('pending', 'processing');

CREATE TABLE periodic_runs (
  name        text PRIMARY KEY,
  last_run_at timestamptz NOT NULL
);

-- +goose Down
DROP TABLE periodic_runs;
DROP TABLE scheduled_jobs;
