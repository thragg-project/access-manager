package repo

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/thragg-project/access-manager/internal/core"
	apperrors "github.com/thragg-project/access-manager/internal/errors"
	"github.com/thragg-project/access-manager/internal/repo/sqlc"
	"github.com/thragg-project/access-manager/pkg/database"
)

type Repository struct{ Pool database.Queryer }

func (r Repository) q(
	ctx context.Context,
) *sqlc.Queries {
	return sqlc.New(database.DBTX(ctx, r.Pool))
}

func translate(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return apperrors.ErrNotFound
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		switch pg.Code {
		case "23505", "23503":
			return apperrors.ErrConflict
		case "23514", "22001":
			return apperrors.ErrInvalidArgument
		}
	}
	return err
}

func (r Repository) Provision(ctx context.Context, i core.Identity) (core.Principal, bool, error) {
	q := r.q(ctx)
	p, err := q.InsertPrincipal(ctx, sqlc.InsertPrincipalParams(i))
	created := err == nil
	// A new statement takes a fresh READ COMMITTED snapshot after a concurrent insert.
	if errors.Is(err, pgx.ErrNoRows) {
		p, err = q.FindPrincipal(
			ctx,
			sqlc.FindPrincipalParams{
				IdentitySource:  i.IdentitySource,
				ExternalSubject: i.ExternalSubject,
			},
		)
	}
	return core.Principal(p), created, translate(err)
}

func (r Repository) SetActor(ctx context.Context, actor string) error {
	return translate(r.q(ctx).SetActor(ctx, actor))
}

func (r Repository) LockPrincipal(ctx context.Context, id uuid.UUID) (core.Principal, error) {
	v, err := r.q(ctx).LockPrincipal(ctx, id)
	return core.Principal(v), translate(err)
}

func (r Repository) SetPrincipal(
	ctx context.Context,
	id uuid.UUID,
	enabled bool,
) (core.Principal, error) {
	v, err := r.q(ctx).SetPrincipal(ctx, sqlc.SetPrincipalParams{ID: id, Enabled: enabled})
	return core.Principal(v), translate(err)
}

func (r Repository) InsertOrg(ctx context.Context, name string) (core.Organization, error) {
	v, err := r.q(ctx).InsertOrg(ctx, name)
	return core.Organization(v), translate(err)
}

func (r Repository) Orgs(ctx context.Context, id uuid.UUID) ([]core.Organization, error) {
	rows, err := r.q(ctx).Orgs(ctx, id)
	result := make([]core.Organization, len(rows))
	for i, v := range rows {
		result[i] = core.Organization(v)
	}
	return result, translate(err)
}

func (r Repository) GetOrg(ctx context.Context, org uuid.UUID) (core.Organization, error) {
	v, err := r.q(ctx).GetOrg(ctx, org)
	return core.Organization(v), translate(err)
}

func (r Repository) LockOrg(ctx context.Context, org uuid.UUID) (core.Organization, error) {
	v, err := r.q(ctx).LockOrg(ctx, org)
	return core.Organization(v), translate(err)
}

func (r Repository) UpdateOrg(
	ctx context.Context,
	org uuid.UUID,
	name string,
) (core.Organization, error) {
	v, err := r.q(ctx).UpdateOrg(ctx, sqlc.UpdateOrgParams{ID: org, Name: name})
	return core.Organization(v), translate(err)
}

func (r Repository) DeleteOrg(ctx context.Context, org uuid.UUID) error {
	return translate(r.q(ctx).DeleteOrg(ctx, org))
}

func (r Repository) InsertMember(ctx context.Context, org, id uuid.UUID) (core.Membership, error) {
	v, err := r.q(ctx).
		InsertMember(ctx, sqlc.InsertMemberParams{OrganizationID: org, PrincipalID: id})
	return core.Membership(v), translate(err)
}

func (r Repository) SetMember(
	ctx context.Context,
	org, id uuid.UUID,
	enabled bool,
) (core.Membership, error) {
	v, err := r.q(ctx).
		SetMember(ctx, sqlc.SetMemberParams{OrganizationID: org, PrincipalID: id, Enabled: enabled})
	return core.Membership(v), translate(err)
}

func (r Repository) DeleteMember(ctx context.Context, org, id uuid.UUID) (core.Membership, error) {
	v, err := r.q(ctx).
		DeleteMember(ctx, sqlc.DeleteMemberParams{OrganizationID: org, PrincipalID: id})
	return core.Membership(v), translate(err)
}

func (r Repository) Members(
	ctx context.Context,
	org uuid.UUID,
	query string,
	limit, offset int32,
) ([]core.Member, error) {
	rows, err := r.q(ctx).
		Members(ctx, sqlc.MembersParams{OrganizationID: org, Query: query, PageSize: limit, PageOffset: offset})
	result := make([]core.Member, len(rows))
	for i, v := range rows {
		result[i] = core.Member(v)
	}
	return result, translate(err)
}

func (r Repository) Member(ctx context.Context, org, id uuid.UUID) (core.Member, error) {
	v, err := r.q(ctx).Member(ctx, sqlc.MemberParams{OrganizationID: org, ID: id})
	return core.Member(v), translate(err)
}

func (r Repository) InsertRole(ctx context.Context, role core.Role) (core.Role, error) {
	v, err := r.q(ctx).
		InsertRole(ctx, sqlc.InsertRoleParams{OrganizationID: role.OrganizationID, Name: role.Name, Permissions: role.Permissions, SystemRole: role.SystemRole})
	return core.Role(v), translate(err)
}

func (r Repository) UpdateRole(ctx context.Context, role core.Role) (core.Role, error) {
	v, err := r.q(ctx).
		UpdateRole(ctx, sqlc.UpdateRoleParams{OrganizationID: role.OrganizationID, Name: role.Name, Permissions: role.Permissions, ID: role.ID})
	return core.Role(v), translate(err)
}

func (r Repository) DeleteRole(ctx context.Context, org, id uuid.UUID) error {
	return translate(r.q(ctx).DeleteRole(ctx, sqlc.DeleteRoleParams{OrganizationID: org, ID: id}))
}

func (r Repository) Roles(ctx context.Context, org uuid.UUID) ([]core.Role, error) {
	rows, err := r.q(ctx).Roles(ctx, org)
	result := make([]core.Role, len(rows))
	for i, v := range rows {
		result[i] = core.Role(v)
	}
	return result, translate(err)
}

func (r Repository) Role(ctx context.Context, org, id uuid.UUID) (core.Role, error) {
	v, err := r.q(ctx).Role(ctx, sqlc.RoleParams{OrganizationID: org, ID: id})
	return core.Role(v), translate(err)
}

func (r Repository) InsertBinding(ctx context.Context, b core.Binding) (core.Binding, error) {
	v, err := r.q(ctx).
		InsertBinding(ctx, sqlc.InsertBindingParams{OrganizationID: b.OrganizationID, PrincipalID: b.PrincipalID, RoleID: b.RoleID, ResourceType: b.ResourceType, ResourceID: b.ResourceID})
	return core.Binding(v), translate(err)
}

func (r Repository) UpdateBinding(
	ctx context.Context,
	org, id, role uuid.UUID,
) (core.Binding, error) {
	v, err := r.q(ctx).
		UpdateBinding(ctx, sqlc.UpdateBindingParams{OrganizationID: org, ID: id, RoleID: role})
	return core.Binding(v), translate(err)
}

func (r Repository) DeleteBinding(ctx context.Context, org, id uuid.UUID) error {
	return translate(
		r.q(ctx).DeleteBinding(ctx, sqlc.DeleteBindingParams{OrganizationID: org, ID: id}),
	)
}

func (r Repository) Binding(ctx context.Context, org, id uuid.UUID) (core.Binding, error) {
	v, err := r.q(ctx).Binding(ctx, sqlc.BindingParams{OrganizationID: org, ID: id})
	return core.Binding(v), translate(err)
}

func (r Repository) Bindings(ctx context.Context, org uuid.UUID) ([]core.Binding, error) {
	rows, err := r.q(ctx).Bindings(ctx, org)
	result := make([]core.Binding, len(rows))
	for i, v := range rows {
		result[i] = core.Binding(v)
	}
	return result, translate(err)
}

func (r Repository) IsOwner(ctx context.Context, org, id uuid.UUID) (bool, error) {
	return r.q(ctx).IsOwner(ctx, sqlc.IsOwnerParams{OrganizationID: org, PrincipalID: id})
}

func (r Repository) HasOtherOwner(ctx context.Context, org, id uuid.UUID) (bool, error) {
	return r.q(ctx).
		HasOtherOwner(ctx, sqlc.HasOtherOwnerParams{OrganizationID: org, PrincipalID: id})
}

func (r Repository) Grants(ctx context.Context, org, id uuid.UUID) ([]core.Grant, error) {
	rows, err := r.q(ctx).Grants(ctx, sqlc.GrantsParams{OrganizationID: org, PrincipalID: id})
	result := make([]core.Grant, len(rows))
	for i, v := range rows {
		result[i] = core.Grant(v)
	}
	return result, translate(err)
}

func (r Repository) Assignments(ctx context.Context, org, id uuid.UUID) ([]core.Grant, error) {
	rows, err := r.q(ctx).
		Assignments(ctx, sqlc.AssignmentsParams{OrganizationID: org, PrincipalID: id})
	result := make([]core.Grant, len(rows))
	for i, v := range rows {
		result[i] = core.Grant(v)
	}
	return result, translate(err)
}

func (r Repository) HasBindings(ctx context.Context, org, id uuid.UUID) (bool, error) {
	return r.q(ctx).HasBindings(ctx, sqlc.HasBindingsParams{OrganizationID: org, RoleID: id})
}
