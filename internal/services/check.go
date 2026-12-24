package services

import (
	"context"
	"slices"

	"github.com/google/uuid"

	"github.com/thragg-project/access-manager/internal/core"
)

func (s *Service) Catalog() []core.Permission { return s.policy.Types.Catalog() }

func (s *Service) Check(ctx context.Context, c core.Check) (bool, error) {
	results, err := s.Batch(ctx, []core.Check{c})
	if err != nil {
		return false, err
	}
	return results[0], nil
}

// Reuse one membership/grant snapshot per subject and organization within
// this batch only. The caller decides how to combine the independent answers.
func (s *Service) Batch(ctx context.Context, checks []core.Check) ([]bool, error) {
	type subject struct{ org, id uuid.UUID }
	snapshots := make(map[subject]core.Grants)
	results := make([]bool, len(checks))
	for i, c := range checks {
		if c.PrincipalID == uuid.Nil || !c.Resource.Valid(c.OrganizationID) ||
			!s.policy.Types.Known(c.Resource.Type, c.Permission) {
			continue
		}
		key := subject{c.OrganizationID, c.PrincipalID}
		grants, ok := snapshots[key]
		if !ok {
			rows, err := s.repo.Grants(ctx, key.org, key.id)
			if err != nil {
				return make([]bool, len(checks)), err
			}
			grants = rows
			snapshots[key] = grants
		}
		results[i] = grants.Allows(key.org, c.Resource, c.Permission)
	}
	return results, nil
}

func (s *Service) Accessible(
	ctx context.Context,
	id, org uuid.UUID,
	kind, code string,
) ([]string, error) {
	ids := []string{}
	if !s.policy.Types.Known(kind, code) || org == uuid.Nil || id == uuid.Nil {
		return ids, nil
	}
	grants, err := s.repo.Grants(ctx, org, id)
	if err != nil {
		return ids, err
	}
	for _, b := range grants {
		if b.ResourceType == kind && slices.Contains(b.Permissions, code) {
			ids = append(ids, b.ResourceID)
		}
	}
	slices.Sort(ids)
	return slices.Compact(ids), nil
}
