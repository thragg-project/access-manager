-- name: SetActor :exec
SELECT set_config('access.actor_id', $1::text, true);

-- name: InsertPrincipal :one
INSERT INTO principals(identity_source, external_subject, kind) VALUES ($1,$2,$3)
ON CONFLICT (identity_source,external_subject) DO NOTHING RETURNING *;

-- name: FindPrincipal :one
SELECT * FROM principals WHERE identity_source=$1 AND external_subject=$2;

-- name: LockPrincipal :one
SELECT * FROM principals WHERE id=$1 FOR SHARE;

-- name: SetPrincipal :one
UPDATE principals SET enabled=$2 WHERE id=$1 RETURNING *;

-- name: InsertOrg :one
INSERT INTO organizations(name) VALUES ($1) RETURNING *;

-- name: Orgs :many
SELECT o.* FROM organizations o JOIN memberships m ON o.id=m.organization_id
JOIN principals p ON p.id=m.principal_id
WHERE p.id=$1 AND p.enabled AND m.enabled AND EXISTS (
    SELECT 1 FROM bindings b JOIN roles r ON r.id=b.role_id
    WHERE b.organization_id=o.id AND b.principal_id=p.id AND b.resource_type='organization'
        AND 'organization.read'=ANY(r.permissions)
) ORDER BY o.id;

-- name: GetOrg :one
SELECT * FROM organizations WHERE id=$1;

-- name: LockOrg :one
SELECT * FROM organizations WHERE id=$1 FOR UPDATE;

-- name: UpdateOrg :one
UPDATE organizations SET name=$2 WHERE id=$1 RETURNING *;

-- name: DeleteOrg :exec
DELETE FROM organizations WHERE id=$1;

-- name: InsertMember :one
INSERT INTO memberships(organization_id,principal_id) VALUES ($1,$2) RETURNING *;

-- name: SetMember :one
UPDATE memberships SET enabled=$3 WHERE organization_id=$1 AND principal_id=$2 RETURNING *;

-- name: DeleteMember :one
DELETE FROM memberships WHERE organization_id=$1 AND principal_id=$2 RETURNING *;

-- name: Members :many
SELECT p.*, m.enabled AS membership_enabled FROM memberships m JOIN principals p ON p.id=m.principal_id
WHERE m.organization_id=$1
AND (strpos(lower(p.external_subject),lower(sqlc.arg(query)::text))>0 OR p.id::text=sqlc.arg(query)::text)
ORDER BY p.id LIMIT @page_size OFFSET @page_offset;

-- name: Member :one
SELECT p.*, m.enabled AS membership_enabled FROM memberships m JOIN principals p ON p.id=m.principal_id
WHERE m.organization_id=$1 AND p.id=$2;

-- name: InsertRole :one
INSERT INTO roles(organization_id,name,permissions,system_role) VALUES ($1,$2,$3,$4) RETURNING *;

-- name: UpdateRole :one
UPDATE roles SET name=$3,permissions=$4 WHERE organization_id=$1 AND id=$2 AND NOT system_role RETURNING *;

-- name: DeleteRole :exec
DELETE FROM roles WHERE organization_id=$1 AND id=$2 AND NOT system_role;

-- name: Roles :many
SELECT * FROM roles WHERE organization_id=$1 ORDER BY name;

-- name: Role :one
SELECT * FROM roles WHERE organization_id=$1 AND id=$2;

-- name: InsertBinding :one
INSERT INTO bindings(organization_id,principal_id,role_id,resource_type,resource_id)
VALUES ($1,$2,$3,$4,$5) RETURNING *;

-- name: UpdateBinding :one
UPDATE bindings SET role_id=$3 WHERE organization_id=$1 AND id=$2 RETURNING *;

-- name: DeleteBinding :exec
DELETE FROM bindings WHERE organization_id=$1 AND id=$2;

-- name: Binding :one
SELECT * FROM bindings WHERE organization_id=$1 AND id=$2;

-- name: Bindings :many
SELECT * FROM bindings WHERE organization_id=$1 ORDER BY id;

-- name: Grants :many
SELECT b.*,r.permissions FROM bindings b
JOIN roles r ON r.organization_id=b.organization_id AND r.id=b.role_id
JOIN memberships m ON m.organization_id=b.organization_id AND m.principal_id=b.principal_id
JOIN principals p ON p.id=b.principal_id
WHERE b.organization_id=$1 AND b.principal_id=$2 AND m.enabled AND p.enabled ORDER BY b.id;

-- name: IsOwner :one
SELECT EXISTS(SELECT 1 FROM bindings b JOIN roles r ON r.id=b.role_id
 WHERE b.organization_id=$1 AND b.principal_id=$2 AND r.system_role AND r.name='owner');

-- name: HasOtherOwner :one
SELECT EXISTS(SELECT 1 FROM bindings b JOIN roles r ON r.id=b.role_id
 JOIN principals p ON p.id=b.principal_id JOIN memberships m ON m.organization_id=b.organization_id AND m.principal_id=p.id
 WHERE b.organization_id=$1 AND b.principal_id<>$2 AND p.enabled AND m.enabled AND r.system_role AND r.name='owner');

-- name: Assignments :many
SELECT b.*,r.permissions FROM bindings b
JOIN roles r ON r.organization_id=b.organization_id AND r.id=b.role_id
WHERE b.organization_id=$1 AND b.principal_id=$2 ORDER BY b.id;

-- name: HasBindings :one
SELECT EXISTS(SELECT 1 FROM bindings WHERE organization_id=$1 AND role_id=$2);
