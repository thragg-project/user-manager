package app

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/thragg-project/user-manager/internal/access"
	"github.com/thragg-project/user-manager/internal/core"
	"github.com/thragg-project/user-manager/internal/heartbeat"
	"github.com/thragg-project/user-manager/internal/outbox"
	"github.com/thragg-project/user-manager/internal/repo"
	"github.com/thragg-project/user-manager/internal/services"
	"github.com/thragg-project/user-manager/pkg/database"
	"github.com/thragg-project/user-manager/pkg/probes"
)

type Container struct {
	DBPool  *pgxpool.Pool
	Probes  *probes.Probes
	Service *services.Service
}

func NewContainer(ctx context.Context, cfg Config) (Container, error) {
	c := cfg.Access
	policy := services.Policy{
		Sources: c.Sources,
		Admin: core.Identity{
			IdentitySource:  c.AdminSource,
			ExternalSubject: c.AdminSubject,
			Kind:            core.Human,
		},
	}
	if c.AdminID != "" {
		id, err := uuid.Parse(c.AdminID)
		if err != nil || id == uuid.Nil {
			return Container{}, fmt.Errorf("invalid BOOTSTRAP_PRINCIPAL_ID")
		}
		policy.AdminID = id
	}
	if !policy.Valid() {
		return Container{}, fmt.Errorf("invalid identity sources or bootstrap identity")
	}
	client, err := access.New(c.URL)
	if err != nil {
		return Container{}, err
	}
	db, err := database.GetConnectionPool(ctx, cfg.Database.DSN())
	if err != nil {
		return Container{}, err
	}
	return Container{
		DBPool: db,
		Probes: heartbeat.NewProbes(db),
		Service: services.New(
			repo.Repository{Pool: db},
			database.NewTransactor(db),
			outbox.NewPublisher(),
			policy,
			client,
		),
	}, nil
}
func (c Container) Close() { c.DBPool.Close() }
