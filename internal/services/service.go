package services

import (
	"context"

	"github.com/google/uuid"

	"github.com/thragg-project/access-manager/internal/core"
	apperrors "github.com/thragg-project/access-manager/internal/errors"
)

type Policy struct {
	Types                     core.ResourceTypes
	Admin                     uuid.UUID
	AllowOrganizationCreation bool
}

type Service struct {
	repo   Repository
	tx     Transactor
	policy Policy
}

func New(repo Repository, tx Transactor, policy Policy) *Service {
	return &Service{repo: repo, tx: tx, policy: policy}
}

func (s *Service) asActor(
	ctx context.Context,
	actor uuid.UUID,
	fn func(context.Context) error,
) error {
	if actor == uuid.Nil {
		return apperrors.ErrDenied
	}
	return s.tx.WithinTx(ctx, func(ctx context.Context) error {
		if err := s.repo.SetActor(ctx, actor.String()); err != nil {
			return err
		}
		return fn(ctx)
	})
}

// Serialize authorization changes within one organization. Read permissions
// after acquiring the lock so a waiting request observes previous revocations.
func (s *Service) change(
	ctx context.Context,
	actor, org uuid.UUID,
	permission string,
	fn func(context.Context, core.Grants) error,
) error {
	return s.asActor(ctx, actor, func(ctx context.Context) error {
		if _, err := s.repo.LockOrg(ctx, org); err != nil {
			return err
		}
		grants, err := s.repo.Grants(ctx, org, actor)
		if err != nil {
			return err
		}
		if permission != "" && !core.Grants(grants).Allows(org, core.OrgResource(org), permission) {
			return apperrors.ErrDenied
		}
		return fn(ctx, grants)
	})
}

func (s *Service) require(ctx context.Context, actor, org uuid.UUID, permission string) error {
	grants, err := s.repo.Grants(ctx, org, actor)
	if err != nil {
		return err
	}
	if !core.Grants(grants).Allows(org, core.OrgResource(org), permission) {
		return apperrors.ErrDenied
	}
	return nil
}
