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
	_, err := h.pool.Exec(
		ctx,
		"SELECT p.id, i.principal_id, h.initialized_at, s.locale, o.published_at FROM principals p, external_identities i, profiles h, preferences s, outbox o LIMIT 0",
	)
	return err
}
