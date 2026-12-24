package repo

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/thragg-project/user-manager/internal/core"
	apperrors "github.com/thragg-project/user-manager/internal/errors"
	"github.com/thragg-project/user-manager/internal/repo/sqlc"
	"github.com/thragg-project/user-manager/pkg/database"
)

type Repository struct{ Pool database.Queryer }

func (r Repository) q(ctx context.Context) *sqlc.Queries {
	return sqlc.New(database.DBTX(ctx, r.Pool))
}

func (r Repository) Provision(
	ctx context.Context,
	i core.Identity,
	id uuid.UUID,
) (core.Principal, bool, error) {
	q := r.q(ctx)
	key := sqlc.FindIdentityParams{
		IdentitySource:  i.IdentitySource,
		ExternalSubject: i.ExternalSubject,
	}
	row, err := q.FindIdentity(ctx, key)
	created := false
	if errors.Is(err, pgx.ErrNoRows) {
		n, claimErr := q.ClaimIdentity(
			ctx,
			sqlc.ClaimIdentityParams{
				IdentitySource:  i.IdentitySource,
				ExternalSubject: i.ExternalSubject,
				PrincipalID:     id,
			},
		)
		if claimErr != nil {
			return core.Principal{}, false, claimErr
		}
		created = n == 1
		if created {
			row, err = q.InsertPrincipal(ctx, sqlc.InsertPrincipalParams{ID: id, Kind: i.Kind})
			if err == nil && i.Kind == core.Human {
				err = q.CreateProfile(ctx, id)
			}
		} else {
			// A separate statement sees the winner's committed row at READ COMMITTED.
			row, err = q.FindIdentity(ctx, key)
		}
	}
	i.Kind = row.Kind
	return core.Principal{ID: row.ID, Identity: i, Enabled: row.Enabled}, created, err
}

func (r Repository) Audit(ctx context.Context, actor, id uuid.UUID, op string) error {
	return r.q(ctx).Audit(ctx, sqlc.AuditParams{ActorID: actor, PrincipalID: id, Operation: op})
}

func (r Repository) SetEnabled(
	ctx context.Context,
	id uuid.UUID,
	enabled bool,
) (core.Principal, error) {
	q := r.q(ctx)
	row, err := q.SetEnabled(ctx, sqlc.SetEnabledParams{ID: id, Enabled: enabled})
	if errors.Is(err, pgx.ErrNoRows) {
		return core.Principal{}, apperrors.ErrNotFound
	}
	if err != nil {
		return core.Principal{}, err
	}
	i, err := q.IdentityOf(ctx, id)
	return core.Principal{
		ID:      id,
		Enabled: row.Enabled,
		Identity: core.Identity{
			Kind:            row.Kind,
			IdentitySource:  i.IdentitySource,
			ExternalSubject: i.ExternalSubject,
		},
	}, err
}

func (r Repository) Initialize(ctx context.Context, id uuid.UUID, p core.Profile) error {
	return r.q(ctx).Initialize(ctx, sqlc.InitializeParams{
		PrincipalID:   id,
		DisplayName:   p.DisplayName,
		AvatarUrl:     p.AvatarURL,
		VerifiedEmail: p.VerifiedEmail,
	})
}

func (r Repository) Profile(
	ctx context.Context,
	id uuid.UUID,
) (core.Profile, core.Preferences, error) {
	row, err := r.q(ctx).Profile(ctx, id)
	profile := core.Profile{
		DisplayName:   row.DisplayName,
		AvatarURL:     row.AvatarUrl,
		VerifiedEmail: row.VerifiedEmail,
	}
	prefs := core.Preferences{
		Theme:    row.Theme,
		Locale:   row.Locale,
		Timezone: row.Timezone,
	}
	return profile, prefs, err
}

func optional(s *string) pgtype.Text {
	if s == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *s, Valid: true}
}

func (r Repository) Update(
	ctx context.Context,
	id uuid.UUID,
	c core.Changes,
) (core.Preferences, error) {
	row, err := r.q(ctx).
		UpdatePreferences(ctx, sqlc.UpdatePreferencesParams{PrincipalID: id, Theme: optional(c.Theme), Locale: optional(c.Locale), Timezone: optional(c.Timezone)})
	return core.Preferences{Theme: row.Theme, Locale: row.Locale, Timezone: row.Timezone}, err
}

func (r Repository) Candidates(
	ctx context.Context,
	email string,
	after uuid.UUID,
) ([]uuid.UUID, error) {
	return r.q(ctx).EmailCandidates(ctx, sqlc.EmailCandidatesParams{Email: email, AfterID: after})
}

func (r Repository) Cards(ctx context.Context, ids []uuid.UUID) ([]core.Card, error) {
	rows, err := r.q(ctx).Cards(ctx, ids)
	cards := make([]core.Card, len(rows))
	for i, v := range rows {
		cards[i] = core.Card{
			PrincipalID: v.PrincipalID,
			DisplayName: v.DisplayName,
			AvatarURL:   v.AvatarUrl,
		}
	}
	return cards, err
}
