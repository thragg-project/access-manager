package services

import (
	"context"

	"github.com/google/uuid"

	"github.com/thragg-project/access-manager/internal/core"
	apperrors "github.com/thragg-project/access-manager/internal/errors"
)

func (s *Service) Bindings(ctx context.Context, actor, org uuid.UUID) ([]core.Binding, error) {
	if err := s.require(ctx, actor, org, core.RolesRead); err != nil {
		return nil, err
	}
	return s.repo.Bindings(ctx, org)
}

func (s *Service) Binding(ctx context.Context, actor, org, id uuid.UUID) (core.Binding, error) {
	if err := s.require(ctx, actor, org, core.RolesRead); err != nil {
		return core.Binding{}, err
	}
	return s.repo.Binding(ctx, org, id)
}

// BindingActor identifies the human or machine making the change. Only a
// verified owner service may supply an external resource scope.
type BindingActor struct {
	ID           uuid.UUID
	ResourceType string
}

func (s *Service) authorizeBinding(
	ctx context.Context,
	actor BindingActor,
	b core.Binding,
	g core.Grants,
	removing bool,
) error {
	org := b.OrganizationID
	resource := core.Resource{Type: b.ResourceType, ID: b.ResourceID}
	if !resource.Valid(org) {
		return apperrors.ErrInvalidArgument
	}
	if resource.Type == core.Org {
		if actor.ResourceType != "" || !g.Allows(org, resource, core.BindingsManage) {
			return apperrors.ErrDenied
		}
	} else {
		if actor.ResourceType != resource.Type || !s.policy.Types[resource.Type] {
			return apperrors.ErrDenied
		}
		if !g.Allows(org, core.OrgResource(org), core.OrgOwner) &&
			!g.Allows(org, resource, resource.Type+".members.manage") {
			return apperrors.ErrDenied
		}
	}
	role, err := s.repo.Role(ctx, org, b.RoleID)
	if err != nil {
		return err
	}
	if s.policy.Types.RoleType(role.Permissions) != resource.Type ||
		!g.CanGrant(org, resource, role.Permissions) {
		return apperrors.ErrDenied
	}
	if role.SystemRole && role.Name == core.Owner {
		owner, err := s.repo.IsOwner(ctx, org, actor.ID)
		if err != nil {
			return err
		}
		if !owner {
			return apperrors.ErrDenied
		}
		if removing {
			return s.protectOwner(ctx, actor.ID, org, b.PrincipalID, true)
		}
	}
	// Revocation does not require an active recipient.
	if removing {
		return nil
	}
	member, err := s.repo.Member(ctx, org, b.PrincipalID)
	if err != nil {
		return err
	}
	if !member.Enabled || !member.MembershipEnabled {
		return apperrors.ErrDenied
	}
	return nil
}

func (s *Service) CreateBinding(
	ctx context.Context,
	actor BindingActor,
	b core.Binding,
) (core.Binding, error) {
	var result core.Binding
	err := s.change(
		ctx,
		actor.ID,
		b.OrganizationID,
		"",
		func(ctx context.Context, g core.Grants) error {
			if err := s.authorizeBinding(ctx, actor, b, g, false); err != nil {
				return err
			}
			var err error
			result, err = s.repo.InsertBinding(ctx, b)
			return err
		},
	)
	return result, err
}

func (s *Service) UpdateBinding(
	ctx context.Context,
	actor BindingActor, org, id, role uuid.UUID,
) (core.Binding, error) {
	var result core.Binding
	err := s.change(ctx, actor.ID, org, "", func(ctx context.Context, g core.Grants) error {
		b, err := s.repo.Binding(ctx, org, id)
		if err != nil {
			return err
		}
		if err = s.authorizeBinding(ctx, actor, b, g, true); err != nil {
			return err
		}
		b.RoleID = role
		if err = s.authorizeBinding(ctx, actor, b, g, false); err != nil {
			return err
		}
		result, err = s.repo.UpdateBinding(ctx, org, id, role)
		return err
	})
	return result, err
}

func (s *Service) DeleteBinding(ctx context.Context, actor BindingActor, org, id uuid.UUID) error {
	return s.change(ctx, actor.ID, org, "", func(ctx context.Context, g core.Grants) error {
		b, err := s.repo.Binding(ctx, org, id)
		if err != nil {
			return err
		}
		if err = s.authorizeBinding(ctx, actor, b, g, true); err != nil {
			return err
		}
		return s.repo.DeleteBinding(ctx, org, id)
	})
}
