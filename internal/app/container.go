package app

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/thragg-project/access-manager/internal/core"
	"github.com/thragg-project/access-manager/internal/heartbeat"
	"github.com/thragg-project/access-manager/internal/outbox"
	"github.com/thragg-project/access-manager/internal/repo"
	"github.com/thragg-project/access-manager/internal/services"
	"github.com/thragg-project/access-manager/pkg/database"
	"github.com/thragg-project/access-manager/pkg/probes"
)

type Container struct {
	DBPool  *pgxpool.Pool
	Probes  *probes.Probes
	Service *services.Service
}

func (c AccessConfig) validate() error {
	if c.AdminSource == "" || !slices.Contains(c.Sources, c.AdminSource) ||
		strings.TrimSpace(c.AdminSubject) == "" ||
		len(c.AdminSubject) > 512 ||
		strings.TrimSpace(c.AdminSubject) != c.AdminSubject {
		return fmt.Errorf("explicit trusted bootstrap identity required")
	}
	for _, s := range c.Sources {
		if s == "" || strings.TrimSpace(s) != s || strings.ContainsAny(s, "*\r\n") {
			return fmt.Errorf("invalid trust configuration")
		}
	}
	return nil
}

func NewContainer(ctx context.Context, cfg Config) (Container, error) {
	c := cfg.Access
	if err := c.validate(); err != nil {
		return Container{}, err
	}
	types := core.ResourceTypes{}
	for _, kind := range c.ResourceTypes {
		if !core.ValidExternalType(kind) || types[kind] {
			return Container{}, fmt.Errorf("invalid RESOURCE_TYPES entry %q", kind)
		}
		types[kind] = true
	}
	db, err := database.GetConnectionPool(ctx, cfg.Database.DSN())
	if err != nil {
		return Container{}, err
	}
	policy := services.Policy{
		Sources: c.Sources,
		Types:   types,
		Admin: core.Identity{
			IdentitySource:  c.AdminSource,
			ExternalSubject: c.AdminSubject,
			Kind:            "human",
		},
		AllowOrganizationCreation: c.AllowCreation,
	}
	return Container{
		DBPool: db,
		Probes: heartbeat.NewProbes(db),
		Service: services.New(
			repo.Repository{Pool: db},
			database.NewTransactor(db),
			outbox.NewPublisher(),
			policy,
		),
	}, nil
}

func (c Container) Close() { c.DBPool.Close() }
