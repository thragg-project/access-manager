package services

import (
	"context"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/thragg-project/access-manager/internal/core"
	apperrors "github.com/thragg-project/access-manager/internal/errors"
	"github.com/thragg-project/access-manager/internal/events"
)

type Policy struct {
	Types                     core.ResourceTypes
	Sources                   []string
	Admin                     core.Identity
	AllowOrganizationCreation bool
}

type Service struct {
	repo   Repository
	tx     Transactor
	events EventPublisher
	policy Policy
}

func New(
	repo Repository,
	tx Transactor,
	events EventPublisher,
	policy Policy,
) *Service {
	return &Service{repo: repo, tx: tx, events: events, policy: policy}
}

func (s *Service) valid(i core.Identity) bool {
	subject := i.ExternalSubject
	return i.IdentitySource != "" && slices.Contains(s.policy.Sources, i.IdentitySource) &&
		subject != "" && len(subject) <= 512 && strings.TrimSpace(subject) == subject &&
		!strings.ContainsAny(subject, "\x00\r\n") && (i.Kind == "human" || i.Kind == "machine")
}

func (s *Service) admin(p core.Principal) bool {
	return p.Enabled && p.Kind == "human" && p.IdentitySource == s.policy.Admin.IdentitySource &&
		p.ExternalSubject == s.policy.Admin.ExternalSubject
}

func (s *Service) provision(ctx context.Context, i core.Identity) (core.Principal, error) {
	if !s.valid(i) {
		return core.Principal{}, apperrors.ErrInvalidArgument
	}
	p, created, err := s.repo.Provision(ctx, i)
	if err != nil {
		return core.Principal{}, err
	}
	if p.Kind != i.Kind {
		return core.Principal{}, apperrors.ErrDenied
	}
	if created && p.Kind == "human" {
		err = s.events.Publish(
			ctx,
			Event{
				AggregateType: "principal",
				AggregateID:   p.ID.String(),
				EventType:     "created",
				Payload:       events.PrincipalCreatedSchema{PrincipalId: p.ID.String()},
			},
		)
	}
	return p, err
}

// Resolve runs only for identity assertions received from the authenticated gateway.
func (s *Service) Resolve(ctx context.Context, i core.Identity) (core.Principal, error) {
	var p core.Principal
	err := s.tx.WithinTx(ctx, func(ctx context.Context) error {
		var err error
		p, err = s.provision(ctx, i)
		if err != nil {
			return err
		}
		if !p.Enabled {
			return apperrors.ErrDenied
		}
		return nil
	})
	if err != nil {
		return core.Principal{}, err
	}
	return p, nil
}

func (s *Service) asActor(
	ctx context.Context,
	actor uuid.UUID,
	fn func(context.Context, core.Principal) error,
) error {
	return s.tx.WithinTx(ctx, func(ctx context.Context) error {
		p, err := s.repo.LockPrincipal(ctx, actor)
		if err != nil {
			return err
		}
		if !p.Enabled {
			return apperrors.ErrDenied
		}
		if err = s.repo.SetActor(ctx, p.ID.String()); err != nil {
			return err
		}
		return fn(ctx, p)
	})
}

func (s *Service) Register(
	ctx context.Context,
	actor uuid.UUID,
	i core.Identity,
) (core.Principal, error) {
	var p core.Principal
	err := s.asActor(ctx, actor, func(ctx context.Context, a core.Principal) error {
		if !s.admin(a) {
			return apperrors.ErrDenied
		}
		var err error
		p, err = s.provision(ctx, i)
		return err
	})
	return p, err
}

func (s *Service) SetPrincipal(
	ctx context.Context,
	actor, id uuid.UUID,
	enabled bool,
) (core.Principal, error) {
	var p core.Principal
	err := s.asActor(ctx, actor, func(ctx context.Context, a core.Principal) error {
		if !s.admin(a) || id == actor {
			return apperrors.ErrDenied
		}
		var err error
		p, err = s.repo.SetPrincipal(ctx, id, enabled)
		return err
	})
	return p, err
}

// Serialize authorization changes within one organization. Read permissions
// after acquiring the lock so a waiting request observes previous revocations.
func (s *Service) change(
	ctx context.Context,
	actor, org uuid.UUID,
	permission string,
	fn func(context.Context, core.Grants) error,
) error {
	return s.asActor(ctx, actor, func(ctx context.Context, _ core.Principal) error {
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
