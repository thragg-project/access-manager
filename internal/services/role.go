package services

import (
	"context"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/thragg-project/access-manager/internal/core"
	apperrors "github.com/thragg-project/access-manager/internal/errors"
)

func (s *Service) Roles(ctx context.Context, actor, org uuid.UUID) ([]core.Role, error) {
	if err := s.require(ctx, actor, org, core.RolesRead); err != nil {
		return nil, err
	}
	return s.repo.Roles(ctx, org)
}

func (s *Service) Role(ctx context.Context, actor, org, id uuid.UUID) (core.Role, error) {
	if err := s.require(ctx, actor, org, core.RolesRead); err != nil {
		return core.Role{}, err
	}
	return s.repo.Role(ctx, org, id)
}

func (s *Service) editable(
	ctx context.Context,
	org, id uuid.UUID,
	g core.Grants,
	newType string,
) error {
	old, err := s.repo.Role(ctx, org, id)
	if err != nil {
		return err
	}
	if old.SystemRole || !g.CanGrant(org, core.OrgResource(org), old.Permissions) {
		return apperrors.ErrDenied
	}
	if newType != "" && s.policy.Types.RoleType(old.Permissions) != newType {
		return apperrors.ErrConflict
	}
	// Editing a bound role changes existing assignments as well.
	if !g.Allows(org, core.OrgResource(org), core.BindingsManage) {
		bound, err := s.repo.HasBindings(ctx, org, id)
		if err != nil {
			return err
		}
		if bound {
			return apperrors.ErrDenied
		}
	}
	return nil
}

func (s *Service) SaveRole(
	ctx context.Context,
	actor uuid.UUID,
	r core.Role,
	create bool,
) (core.Role, error) {
	var saved core.Role
	org := r.OrganizationID
	err := s.change(
		ctx,
		actor,
		org,
		core.RolesManage,
		func(ctx context.Context, g core.Grants) error {
			r.Name = strings.TrimSpace(r.Name)
			if r.SystemRole || len(r.Permissions) == 0 || r.Name == "" {
				return apperrors.ErrInvalidArgument
			}
			kind := s.policy.Types.RoleType(r.Permissions)
			if kind == "" || slices.Contains(r.Permissions, core.OrgOwner) {
				return apperrors.ErrInvalidArgument
			}
			for i, code := range r.Permissions {
				if slices.Contains(r.Permissions[:i], code) {
					return apperrors.ErrInvalidArgument
				}
			}
			if !g.CanGrant(org, core.OrgResource(org), r.Permissions) {
				return apperrors.ErrDenied
			}
			var err error
			if create {
				saved, err = s.repo.InsertRole(ctx, r)
				return err
			}
			if err = s.editable(ctx, org, r.ID, g, kind); err != nil {
				return err
			}
			saved, err = s.repo.UpdateRole(ctx, r)
			return err
		},
	)
	return saved, err
}

func (s *Service) DeleteRole(ctx context.Context, actor, org, id uuid.UUID) error {
	return s.change(
		ctx,
		actor,
		org,
		core.RolesManage,
		func(ctx context.Context, g core.Grants) error {
			if err := s.editable(ctx, org, id, g, ""); err != nil {
				return err
			}
			return s.repo.DeleteRole(ctx, org, id)
		},
	)
}
