package heartbeat

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

type (
	ReadinessHeartbeat struct {
		pool *pgxpool.Pool
	}
)

func NewReadinessHeartbeat(pool *pgxpool.Pool) *ReadinessHeartbeat {
	return &ReadinessHeartbeat{
		pool: pool,
	}
}

func (h *ReadinessHeartbeat) Beat(ctx context.Context) error {
	_, err := h.pool.Exec(ctx, "SELECT b.id,o.published_at FROM bindings b,outbox o LIMIT 0")
	return err
}
