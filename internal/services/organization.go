package services

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"github.com/thragg-project/access-manager/internal/core"
	apperrors "github.com/thragg-project/access-manager/internal/errors"
)

func (s *Service) CreateOrganization(
	ctx context.Context,
	actor uuid.UUID,
	name string,
) (core.Organization, error) {
	var org core.Organization
	err := s.asActor(ctx, actor, func(ctx context.Context) error {
		if actor != s.policy.Admin && !s.policy.AllowOrganizationCreation {
			return apperrors.ErrDenied
		}
		var err error
		org, err = s.repo.InsertOrg(ctx, strings.TrimSpace(name))
		if err != nil {
			return err
		}
		if _, err = s.repo.InsertMember(ctx, org.ID, actor); err != nil {
			return err
		}
		for _, r := range s.policy.Types.SystemRoles(org.ID) {
			role, err := s.repo.InsertRole(ctx, r)
			if err != nil {
				return err
			}
			if role.Name == core.Owner {
				_, err = s.repo.InsertBinding(
					ctx,
					core.Binding{
						OrganizationID: org.ID,
						PrincipalID:    actor,
						RoleID:         role.ID,
						ResourceType:   core.Org,
						ResourceID:     org.ID.String(),
					},
				)
				if err != nil {
					return err
				}
			}
		}
		return nil
	})
	return org, err
}

func (s *Service) Organizations(ctx context.Context, actor uuid.UUID) ([]core.Organization, error) {
	return s.repo.Orgs(ctx, actor)
}

func (s *Service) Organization(
	ctx context.Context,
	actor, org uuid.UUID,
) (core.Organization, error) {
	if err := s.require(ctx, actor, org, core.OrgRead); err != nil {
		return core.Organization{}, err
	}
	return s.repo.GetOrg(ctx, org)
}

func (s *Service) UpdateOrganization(
	ctx context.Context,
	actor, org uuid.UUID,
	name string,
) (core.Organization, error) {
	var result core.Organization
	err := s.change(
		ctx,
		actor,
		org,
		core.OrgUpdate,
		func(ctx context.Context, _ core.Grants) error {
			var err error
			result, err = s.repo.UpdateOrg(ctx, org, strings.TrimSpace(name))
			return err
		},
	)
	return result, err
}

func (s *Service) DeleteOrganization(ctx context.Context, actor, org uuid.UUID) error {
	return s.change(
		ctx,
		actor,
		org,
		core.OrgDelete,
		func(ctx context.Context, _ core.Grants) error {
			return s.repo.DeleteOrg(ctx, org)
		},
	)
}

// FilterMembers returns only active members, never identities outside the organization.
func (s *Service) FilterMembers(
	ctx context.Context,
	actor, org uuid.UUID,
	permission string,
	ids []uuid.UUID,
) ([]uuid.UUID, error) {
	if !s.policy.Types.Known(core.Org, permission) || len(ids) > 100 {
		return nil, apperrors.ErrDenied
	}
	if err := s.require(ctx, actor, org, permission); err != nil {
		return nil, err
	}
	return s.repo.ActiveMembers(ctx, org, ids)
}

func (s *Service) Members(
	ctx context.Context,
	actor, org uuid.UUID,
	limit, offset int32,
) ([]core.Membership, error) {
	if err := s.require(ctx, actor, org, core.MembersRead); err != nil {
		return nil, err
	}
	if limit < 1 || limit > 100 || offset < 0 {
		return nil, apperrors.ErrInvalidArgument
	}
	return s.repo.Members(ctx, org, limit, offset)
}

func (s *Service) Member(ctx context.Context, actor, org, id uuid.UUID) (core.Membership, error) {
	if err := s.require(ctx, actor, org, core.MembersRead); err != nil {
		return core.Membership{}, err
	}
	return s.repo.Member(ctx, org, id)
}

func (s *Service) AddMember(
	ctx context.Context,
	actor, org, id uuid.UUID,
) (core.Membership, error) {
	var m core.Membership
	err := s.change(
		ctx,
		actor,
		org,
		core.MembersManage,
		func(ctx context.Context, _ core.Grants) error {
			var err error
			m, err = s.repo.InsertMember(ctx, org, id)
			return err
		},
	)
	return m, err
}

func (s *Service) protectOwner(ctx context.Context, actor, org, id uuid.UUID, removing bool) error {
	owner, err := s.repo.IsOwner(ctx, org, id)
	if err != nil || !owner {
		return err
	}
	trusted, err := s.repo.IsOwner(ctx, org, actor)
	if err != nil {
		return err
	}
	if !trusted {
		return apperrors.ErrDenied
	}
	if removing {
		other, err := s.repo.HasOtherOwner(ctx, org, id)
		if err != nil {
			return err
		}
		if !other {
			return apperrors.ErrConflict
		}
	}
	return nil
}

func (s *Service) SetMember(
	ctx context.Context,
	actor, org, id uuid.UUID,
	enabled bool,
) (core.Membership, error) {
	var m core.Membership
	err := s.change(
		ctx,
		actor,
		org,
		core.MembersManage,
		func(ctx context.Context, g core.Grants) error {
			if err := s.protectOwner(ctx, actor, org, id, !enabled); err != nil {
				return err
			}
			// Reactivating a suspended membership restores its assignments. Require
			// authority over these grants even though they are temporarily ineffective.
			if enabled {
				grants, err := s.repo.Assignments(ctx, org, id)
				if err != nil {
					return err
				}
				for _, b := range grants {
					resource := core.Resource{Type: b.ResourceType, ID: b.ResourceID}
					if !g.CanGrant(org, resource, b.Permissions) {
						return apperrors.ErrDenied
					}
				}
			}
			var err error
			m, err = s.repo.SetMember(ctx, org, id, enabled)
			return err
		},
	)
	return m, err
}

func (s *Service) RemoveMember(ctx context.Context, actor, org, id uuid.UUID) error {
	return s.change(
		ctx,
		actor,
		org,
		core.MembersManage,
		func(ctx context.Context, _ core.Grants) error {
			if err := s.protectOwner(ctx, actor, org, id, true); err != nil {
				return err
			}
			_, err := s.repo.DeleteMember(ctx, org, id)
			return err
		},
	)
}

func (s *Service) Assignments(ctx context.Context, actor, org, id uuid.UUID) ([]core.Grant, error) {
	if actor != id {
		if err := s.require(ctx, actor, org, core.RolesRead); err != nil {
			return nil, err
		}
	}
	m, err := s.repo.Member(ctx, org, id)
	if err != nil {
		return nil, err
	}
	if actor == id && !m.Enabled {
		return nil, apperrors.ErrDenied
	}
	return s.repo.Assignments(ctx, org, id)
}

// ActiveGrants returns assignments for an enabled membership.
// The caller verifies external resource existence and ownership.
func (s *Service) ActiveGrants(ctx context.Context, org, id uuid.UUID) ([]core.Grant, error) {
	return s.repo.Grants(ctx, org, id)
}
