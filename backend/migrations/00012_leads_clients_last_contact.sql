-- When each client last wrote (Phase 1, story 2): Meta may deliver an old
-- message after a newer one, and only the newer one says the current
-- profile name. NULL for clients recorded before this column.

-- +goose Up
ALTER TABLE leads_clients ADD COLUMN last_contact_at timestamptz NULL;

-- +goose Down
ALTER TABLE leads_clients DROP COLUMN last_contact_at;
