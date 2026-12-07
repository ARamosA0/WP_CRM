-- Public catalog of plans (Phase 1, story 3). The same plans as
-- catalog/plans.json, which the landing shows; a test fails if they differ.
-- Prices are whole soles (PEN) per month. The operator edits the catalog
-- from its panel in Phase 2: until then the application only reads it.
-- Numbered 00013 because the branch of story 2 adds 00008–00012.

-- +goose Up
CREATE TABLE billing_plans (
  code             text PRIMARY KEY CHECK (btrim(code) <> ''),
  name             text NOT NULL CHECK (btrim(name) <> ''),
  monthly_price    integer NOT NULL CHECK (monthly_price >= 0),
  included_users   integer NOT NULL CHECK (included_users >= 1),
  extra_user_price integer NOT NULL CHECK (extra_user_price >= 0),
  -- A plain list of texts, at least one and none NULL: one NULL would keep
  -- the whole catalog from being read.
  adds             text[] NOT NULL CHECK (
                     array_ndims(adds) = 1 AND cardinality(adds) >= 1 AND array_position(adds, NULL) IS NULL),
  position         integer NOT NULL UNIQUE
);

REVOKE INSERT, UPDATE, DELETE, TRUNCATE ON billing_plans FROM app_user;

INSERT INTO billing_plans (code, name, monthly_price, included_users, extra_user_price, adds, position) VALUES
  ('gratis',  'Gratis',   0, 1, 10, ARRAY['WhatsApp con un número', 'Chats', 'Clientes', 'Hoy', 'Automatizaciones ya hechas', 'Reportes básicos'], 1),
  ('plan-30', 'Plan 30', 30, 2,  5, ARRAY['Reportes completos', 'Almacenamiento de archivos'], 2),
  ('plan-60', 'Plan 60', 60, 4,  5, ARRAY['Instagram', 'Messenger', 'Enlaces de origen'], 3),
  ('plan-90', 'Plan 90', 90, 6,  5, ARRAY['IA', 'Editor visual de automatizaciones'], 4);

-- +goose Down
DROP TABLE billing_plans;
