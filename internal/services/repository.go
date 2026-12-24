package services

import (
	"context"

	"github.com/google/uuid"

	"github.com/thragg-project/access-manager/internal/core"
)

type Repository interface {
	Provision(ctx context.Context, identity core.Identity) (core.Principal, bool, error)
	SetActor(ctx context.Context, actor string) error
	LockPrincipal(ctx context.Context, id uuid.UUID) (core.Principal, error)
	SetPrincipal(ctx context.Context, id uuid.UUID, enabled bool) (core.Principal, error)
	InsertOrg(ctx context.Context, name string) (core.Organization, error)
	Orgs(ctx context.Context, id uuid.UUID) ([]core.Organization, error)
	GetOrg(ctx context.Context, org uuid.UUID) (core.Organization, error)
	LockOrg(ctx context.Context, org uuid.UUID) (core.Organization, error)
	UpdateOrg(ctx context.Context, org uuid.UUID, name string) (core.Organization, error)
	DeleteOrg(ctx context.Context, org uuid.UUID) error
	InsertMember(ctx context.Context, org, id uuid.UUID) (core.Membership, error)
	SetMember(ctx context.Context, org, id uuid.UUID, enabled bool) (core.Membership, error)
	DeleteMember(ctx context.Context, org, id uuid.UUID) (core.Membership, error)
	Members(
		ctx context.Context,
		org uuid.UUID,
		query string,
		limit, offset int32,
	) ([]core.Member, error)
	Member(ctx context.Context, org, id uuid.UUID) (core.Member, error)
	InsertRole(ctx context.Context, r core.Role) (core.Role, error)
	UpdateRole(ctx context.Context, r core.Role) (core.Role, error)
	DeleteRole(ctx context.Context, org, id uuid.UUID) error
	Roles(ctx context.Context, org uuid.UUID) ([]core.Role, error)
	Role(ctx context.Context, org, id uuid.UUID) (core.Role, error)

	HasBindings(ctx context.Context, org, id uuid.UUID) (bool, error)
	InsertBinding(ctx context.Context, b core.Binding) (core.Binding, error)
	UpdateBinding(ctx context.Context, org, id, role uuid.UUID) (core.Binding, error)
	DeleteBinding(ctx context.Context, org, id uuid.UUID) error
	Binding(ctx context.Context, org, id uuid.UUID) (core.Binding, error)
	Bindings(ctx context.Context, org uuid.UUID) ([]core.Binding, error)
	IsOwner(ctx context.Context, org, id uuid.UUID) (bool, error)
	HasOtherOwner(ctx context.Context, org, id uuid.UUID) (bool, error)
	Grants(ctx context.Context, org, id uuid.UUID) ([]core.Grant, error)
	Assignments(ctx context.Context, org, id uuid.UUID) ([]core.Grant, error)
}
