-- +goose Up
CREATE TABLE principals (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    identity_source text NOT NULL CHECK(length(identity_source) BETWEEN 1 AND 128),
    external_subject text NOT NULL CHECK(length(external_subject) BETWEEN 1 AND 512),
    kind text NOT NULL CHECK(kind IN ('human','machine')),
    enabled boolean NOT NULL DEFAULT true,
    UNIQUE(identity_source, external_subject)
);

CREATE TABLE organizations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name text NOT NULL CHECK(length(trim(name)) BETWEEN 1 AND 128)
);

CREATE TABLE memberships (
    organization_id uuid NOT NULL REFERENCES organizations ON DELETE CASCADE,
    principal_id uuid NOT NULL REFERENCES principals,
    enabled boolean NOT NULL DEFAULT true,
    PRIMARY KEY (organization_id, principal_id)
);
CREATE INDEX memberships_principal ON memberships (principal_id);

CREATE TABLE roles (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id uuid NOT NULL REFERENCES organizations ON DELETE CASCADE,
    name text NOT NULL CHECK(length(trim(name)) BETWEEN 1 AND 128),
    permissions text[] NOT NULL CHECK(cardinality(permissions) > 0),
    system_role boolean NOT NULL,
    UNIQUE (organization_id, id)
);
CREATE UNIQUE INDEX role_names ON roles (organization_id, lower(name));

CREATE TABLE bindings (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id uuid NOT NULL,
    principal_id uuid NOT NULL,
    role_id uuid NOT NULL,
    resource_type text NOT NULL,
    resource_id text NOT NULL,
    FOREIGN KEY (organization_id, principal_id) REFERENCES memberships ON DELETE CASCADE,
    FOREIGN KEY (organization_id, role_id) REFERENCES roles(organization_id,id) ON DELETE CASCADE,
    CHECK ((resource_type = 'organization' AND resource_id = organization_id::text)
        OR (resource_type <> 'organization' AND resource_type ~ '^[a-z][a-z0-9_-]{0,63}$'
            AND length(resource_id) BETWEEN 1 AND 128 AND resource_id = trim(resource_id))),
    UNIQUE(organization_id, principal_id, resource_type, resource_id, role_id)
);
CREATE INDEX bindings_role ON bindings(organization_id, role_id);

-- Keep history even after deleting an organization, member or role.
CREATE TABLE audit_log (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    occurred_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    actor_id uuid NOT NULL,
    entity text NOT NULL,
    operation text NOT NULL,
    organization_id uuid,
    principal_id uuid,
    before_state jsonb,
    after_state jsonb
);
CREATE INDEX audit_org_time ON audit_log(organization_id, occurred_at);

-- +goose StatementBegin
CREATE FUNCTION audit_access() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    record_data jsonb := coalesce(to_jsonb(NEW), to_jsonb(OLD));
BEGIN
    INSERT INTO audit_log(actor_id, entity, operation, organization_id, principal_id, before_state, after_state)
    VALUES (
        coalesce(nullif(current_setting('access.actor_id', true), '')::uuid,
            CASE WHEN TG_TABLE_NAME = 'principals' AND TG_OP = 'INSERT' THEN (record_data ->> 'id')::uuid END),
        TG_TABLE_NAME, TG_OP,
        (record_data ->> CASE WHEN TG_TABLE_NAME = 'organizations' THEN 'id' ELSE 'organization_id' END)::uuid,
        (record_data ->> CASE WHEN TG_TABLE_NAME = 'principals' THEN 'id' ELSE 'principal_id' END)::uuid,
        to_jsonb(OLD), to_jsonb(NEW)
    );
    RETURN NULL;
END $$;
-- +goose StatementEnd
CREATE TRIGGER audit_principals AFTER INSERT OR UPDATE OR DELETE ON principals FOR EACH ROW EXECUTE FUNCTION audit_access();
CREATE TRIGGER audit_organizations AFTER INSERT OR UPDATE OR DELETE ON organizations FOR EACH ROW EXECUTE FUNCTION audit_access();
CREATE TRIGGER audit_memberships AFTER INSERT OR UPDATE OR DELETE ON memberships FOR EACH ROW EXECUTE FUNCTION audit_access();
CREATE TRIGGER audit_roles AFTER INSERT OR UPDATE OR DELETE ON roles FOR EACH ROW EXECUTE FUNCTION audit_access();
CREATE TRIGGER audit_bindings AFTER INSERT OR UPDATE OR DELETE ON bindings FOR EACH ROW EXECUTE FUNCTION audit_access();

-- +goose Down
DROP TABLE bindings, roles, memberships, organizations, principals, audit_log;
DROP FUNCTION audit_access();
