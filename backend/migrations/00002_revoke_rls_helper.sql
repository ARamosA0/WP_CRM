-- Only the schema owner sets up row-level security, from migrations. The
-- application role keeps EXECUTE on app_current_org, which the policies call.

-- +goose Up
REVOKE EXECUTE ON FUNCTION app_enable_tenant_rls(regclass) FROM PUBLIC;

-- +goose Down
GRANT EXECUTE ON FUNCTION app_enable_tenant_rls(regclass) TO PUBLIC;
