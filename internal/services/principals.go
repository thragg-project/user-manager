package services

import (
	"context"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/thragg-project/user-manager/internal/core"
	apperrors "github.com/thragg-project/user-manager/internal/errors"
	"github.com/thragg-project/user-manager/internal/events"
)

type Repository interface {
	Provision(context.Context, core.Identity, uuid.UUID) (core.Principal, bool, error)
	Audit(context.Context, uuid.UUID, uuid.UUID, string) error
	SetEnabled(context.Context, uuid.UUID, bool) (core.Principal, error)
	Initialize(context.Context, uuid.UUID, core.Profile) error
	Profile(context.Context, uuid.UUID) (core.Profile, core.Preferences, error)
	Update(context.Context, uuid.UUID, core.Changes) (core.Preferences, error)
	Candidates(context.Context, string, uuid.UUID) ([]uuid.UUID, error)
	Cards(context.Context, []uuid.UUID) ([]core.Card, error)
}

type Policy struct {
	Sources []string
	Admin   core.Identity
	AdminID uuid.UUID
}

func (p Policy) trusted(i core.Identity) bool {
	s := i.ExternalSubject
	return i.IdentitySource != "" && slices.Contains(p.Sources, i.IdentitySource) && s != "" &&
		len(s) <= 512 &&
		utf8.ValidString(s) &&
		strings.TrimSpace(s) == s &&
		strings.IndexFunc(s, unicode.IsControl) < 0 &&
		(i.Kind == core.Human || i.Kind == core.Machine)
}

func (p Policy) Valid() bool {
	if len(p.Sources) == 0 {
		return false
	}
	for _, source := range p.Sources {
		if source == "" || len(source) > 128 || strings.TrimSpace(source) != source ||
			strings.ContainsAny(source, "*,\r\n") {
			return false
		}
	}
	if p.Admin.IdentitySource == "" && p.Admin.ExternalSubject == "" {
		return p.AdminID == uuid.Nil
	}
	return p.Admin.Kind == core.Human && p.trusted(p.Admin)
}

type Service struct {
	repo   Repository
	tx     Transactor
	events EventPublisher
	policy Policy
	acl    Access
}

func New(
	repo Repository,
	tx Transactor,
	events EventPublisher,
	policy Policy,
	acl Access,
) *Service {
	return &Service{repo: repo, tx: tx, events: events, policy: policy, acl: acl}
}

func (s *Service) admin(p core.Principal) bool {
	return p.Enabled && p.Kind == core.Human && p.Identity == s.policy.Admin &&
		(s.policy.AdminID == uuid.Nil || p.ID == s.policy.AdminID)
}

func (s *Service) provision(
	ctx context.Context,
	i core.Identity,
	actor uuid.UUID,
	attrs *Attributes,
) (core.Principal, error) {
	if !s.policy.trusted(i) {
		return core.Principal{}, apperrors.ErrDenied
	}
	id := uuid.New()
	if i.IdentitySource == s.policy.Admin.IdentitySource &&
		i.ExternalSubject == s.policy.Admin.ExternalSubject {
		if i.Kind != core.Human {
			return core.Principal{}, apperrors.ErrDenied
		}
		if s.policy.AdminID != uuid.Nil {
			id = s.policy.AdminID
		}
	}
	var p core.Principal
	err := s.tx.WithinTx(ctx, func(ctx context.Context) error {
		var created bool
		var err error
		p, created, err = s.repo.Provision(ctx, i, id)
		if err != nil {
			return err
		}
		if p.Kind != i.Kind || (!p.Enabled && actor == uuid.Nil) {
			return apperrors.ErrDenied
		}
		if created {
			if actor == uuid.Nil {
				actor = p.ID
			}
			if err = s.repo.Audit(ctx, actor, p.ID, "created"); err != nil {
				return err
			}
			if p.Kind == core.Human {
				err = s.events.Publish(
					ctx,
					Event{
						AggregateType: "principal",
						AggregateID:   p.ID.String(),
						EventType:     "created",
						Payload:       events.PrincipalCreatedSchema{PrincipalId: p.ID.String()},
					},
				)
				if err != nil {
					return err
				}
			}
		}
		if p.Kind == core.Human && attrs != nil {
			return s.repo.Initialize(ctx, p.ID, attrs.profile())
		}
		return nil
	})
	if err != nil {
		return core.Principal{}, err
	}
	return p, nil
}

func (s *Service) Resolve(
	ctx context.Context,
	i core.Identity,
	attrs *Attributes,
) (core.Principal, error) {
	return s.provision(ctx, i, uuid.Nil, attrs)
}

func (s *Service) Register(
	ctx context.Context,
	actor core.Principal,
	i core.Identity,
) (core.Principal, error) {
	if !s.admin(actor) {
		return core.Principal{}, apperrors.ErrDenied
	}
	return s.provision(ctx, i, actor.ID, nil)
}

func (s *Service) SetPrincipal(
	ctx context.Context,
	actor core.Principal,
	id uuid.UUID,
	enabled bool,
) (core.Principal, error) {
	if !s.admin(actor) || id == actor.ID {
		return core.Principal{}, apperrors.ErrDenied
	}
	var p core.Principal
	err := s.tx.WithinTx(ctx, func(ctx context.Context) error {
		var err error
		p, err = s.repo.SetEnabled(ctx, id, enabled)
		if err != nil {
			return err
		}
		op := "disabled"
		if enabled {
			op = "enabled"
		}
		return s.repo.Audit(ctx, actor.ID, id, op)
	})
	return p, err
}
