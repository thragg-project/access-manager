package app

import (
	"context"
	"fmt"
	"os"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/thragg-project/access-manager/internal/core"
	"github.com/thragg-project/access-manager/internal/heartbeat"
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

func NewContainer(ctx context.Context, cfg Config) (Container, error) {
	c := cfg.Access
	var admin uuid.UUID
	if c.AdminID != "" {
		var err error
		admin, err = uuid.Parse(c.AdminID)
		if err != nil || admin == uuid.Nil {
			return Container{}, fmt.Errorf("invalid BOOTSTRAP_PRINCIPAL_ID")
		}
	}
	types := core.NewCatalog()
	for _, path := range c.PermissionFiles {
		raw, err := os.ReadFile(path)
		if err != nil {
			return Container{}, err
		}
		if err = types.Load(raw); err != nil {
			return Container{}, fmt.Errorf("permission file %s: %w", path, err)
		}
	}
	db, err := database.GetConnectionPool(ctx, cfg.Database.DSN())
	if err != nil {
		return Container{}, err
	}
	policy := services.Policy{
		Types: types, Admin: admin,
		AllowOrganizationCreation: c.AllowCreation,
	}
	return Container{
		DBPool: db,
		Probes: heartbeat.NewProbes(db),
		Service: services.New(
			repo.Repository{Pool: db},
			database.NewTransactor(db),
			policy,
		),
	}, nil
}

func (c Container) Close() { c.DBPool.Close() }
