package services

import (
	"context"

	"github.com/google/uuid"

	"github.com/thragg-project/access-manager/internal/core"
)

type Repository interface {
	SetActor(ctx context.Context, actor string) error
	InsertOrg(ctx context.Context, name string) (core.Organization, error)
	Orgs(ctx context.Context, id uuid.UUID) ([]core.Organization, error)
	GetOrg(ctx context.Context, org uuid.UUID) (core.Organization, error)
	LockOrg(ctx context.Context, org uuid.UUID) (core.Organization, error)
	UpdateOrg(ctx context.Context, org uuid.UUID, name string) (core.Organization, error)
	DeleteOrg(ctx context.Context, org uuid.UUID) error
	InsertMember(ctx context.Context, org, id uuid.UUID) (core.Membership, error)
	SetMember(ctx context.Context, org, id uuid.UUID, enabled bool) (core.Membership, error)
	DeleteMember(ctx context.Context, org, id uuid.UUID) (core.Membership, error)
	ActiveMembers(ctx context.Context, org uuid.UUID, ids []uuid.UUID) ([]uuid.UUID, error)
	Members(
		ctx context.Context,
		org uuid.UUID,
		limit, offset int32,
	) ([]core.Membership, error)
	Member(ctx context.Context, org, id uuid.UUID) (core.Membership, error)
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
