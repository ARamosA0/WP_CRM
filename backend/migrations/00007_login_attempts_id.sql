-- Each login attempt gets an id, so a login can reserve its attempt before
-- checking the password and take back exactly that one when it is blocked.

-- +goose Up
ALTER TABLE login_attempts ADD COLUMN id bigserial PRIMARY KEY;

-- +goose Down
ALTER TABLE login_attempts DROP COLUMN id;
