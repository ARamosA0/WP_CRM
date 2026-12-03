-- Base for multi-tenancy: the application role and the row-level security
-- helpers every business table uses (design §7.4).
--
-- goose splits statements at a line ending in ";" and does not understand
-- $$ quoting, so bodies with inner semicolons go between StatementBegin and
-- StatementEnd.

-- +goose Up
-- +goose StatementBegin
DO $$ BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'app_user') THEN
    CREATE ROLE app_user NOLOGIN NOSUPERUSER NOBYPASSRLS;
  END IF;
END $$;
-- +goose StatementEnd
GRANT USAGE ON SCHEMA public TO app_user;
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO app_user;
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT USAGE, SELECT ON SEQUENCES TO app_user;

CREATE FUNCTION app_current_org() RETURNS uuid LANGUAGE sql STABLE
AS $$ SELECT nullif(current_setting('app.organization_id', true), '')::uuid $$;

-- +goose StatementBegin
CREATE FUNCTION app_enable_tenant_rls(tbl regclass) RETURNS void LANGUAGE plpgsql AS $$
BEGIN
  EXECUTE format('ALTER TABLE %s ENABLE ROW LEVEL SECURITY', tbl);
  EXECUTE format('ALTER TABLE %s FORCE ROW LEVEL SECURITY', tbl);
  EXECUTE format('CREATE POLICY tenant_isolation ON %s USING (organization_id = app_current_org()) WITH CHECK (organization_id = app_current_org())', tbl);
END $$;
-- +goose StatementEnd

-- +goose Down
DROP FUNCTION app_enable_tenant_rls(regclass);
DROP FUNCTION app_current_org();
