-- Organizations (businesses) and memberships (design §6.2, §7.4).

-- +goose Up
CREATE TABLE organizations (
  id            uuid PRIMARY KEY,
  name          text NOT NULL,
  business_type text NOT NULL,
  timezone      text NOT NULL,
  hours         jsonb NOT NULL,
  created_at    timestamptz NOT NULL
);

-- organizations has no organization_id: its own id is the organization, so
-- it gets its policy here instead of through app_enable_tenant_rls.
ALTER TABLE organizations ENABLE ROW LEVEL SECURITY;
ALTER TABLE organizations FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON organizations
  USING (id = app_current_org()) WITH CHECK (id = app_current_org());

CREATE TABLE memberships (
  organization_id uuid NOT NULL REFERENCES organizations (id),
  user_id         uuid NOT NULL,
  role            text NOT NULL CHECK (role IN ('owner', 'seller')),
  available       boolean NOT NULL,
  in_rotation     boolean NOT NULL,
  created_at      timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (organization_id, user_id)
);

CREATE INDEX memberships_user ON memberships (user_id);

SELECT app_enable_tenant_rls('memberships');

-- At login no organization is set yet, so RLS hides every membership. This
-- function is the only way through: it returns the memberships of one user,
-- running as its owner. It must be owned by a role that bypasses RLS (the
-- superuser that runs the migrations), since memberships forces RLS.
CREATE FUNCTION app_user_memberships(p_user uuid)
RETURNS TABLE (organization_id uuid, role text, available boolean, in_rotation boolean)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = public
AS $$
  SELECT m.organization_id, m.role, m.available, m.in_rotation
  FROM memberships m
  WHERE m.user_id = p_user
  ORDER BY m.created_at, m.organization_id
$$;

REVOKE EXECUTE ON FUNCTION app_user_memberships(uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION app_user_memberships(uuid) TO app_user;

-- +goose Down
DROP FUNCTION app_user_memberships(uuid);
DROP TABLE memberships;
DROP TABLE organizations;
