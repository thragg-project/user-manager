package services

import (
	"context"
	"net/mail"
	"net/url"
	"slices"
	"strings"
	"time"
	_ "time/tzdata"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/thragg-project/user-manager/internal/core"
	apperrors "github.com/thragg-project/user-manager/internal/errors"
)

const (
	SearchUsers = "organization.users.search"
	ReadMembers = "organization.users.read"
)

type Access interface {
	Check(ctx context.Context, actor, org uuid.UUID, permission string) error
	Filter(
		ctx context.Context,
		actor, org uuid.UUID,
		permission string,
		ids []uuid.UUID,
	) ([]uuid.UUID, error)
}

type Attributes struct {
	Name          string
	Picture       string
	Email         string
	EmailVerified bool
}

func validEmail(value string) bool {
	a, err := mail.ParseAddress(value)
	return err == nil && a.Name == "" && a.Address == value && len(value) <= 254
}

// Ignore unusable presentation attributes. They cannot determine identity.
func (a Attributes) profile() core.Profile {
	var p core.Profile
	if utf8.RuneCountInString(a.Name) <= 160 && strings.IndexFunc(a.Name, unicode.IsControl) < 0 {
		p.DisplayName = strings.TrimSpace(a.Name)
	}
	u, err := url.Parse(a.Picture)
	if err == nil && u.Scheme == "https" && u.Hostname() != "" &&
		u.User == nil && len(a.Picture) <= 2048 {
		p.AvatarURL = a.Picture
	}
	if a.EmailVerified && validEmail(a.Email) {
		p.VerifiedEmail = a.Email
	}
	return p
}

func (s *Service) Me(ctx context.Context, p core.Principal) (core.Me, error) {
	m := core.Me{PrincipalID: p.ID, Kind: p.Kind, PlatformAdmin: s.admin(p)}
	if p.Kind == core.Human {
		profile, prefs, err := s.repo.Profile(ctx, p.ID)
		if err != nil {
			return core.Me{}, err
		}
		m.Profile = &profile
		m.Preferences = &prefs
	}
	return m, nil
}

func (s *Service) Update(
	ctx context.Context,
	p core.Principal,
	patch core.Changes,
) (core.Preferences, error) {
	if p.Kind != core.Human {
		return core.Preferences{}, apperrors.ErrDenied
	}
	if patch == (core.Changes{}) ||
		patch.Locale != nil && !slices.Contains([]string{"auto", "ru", "en"}, *patch.Locale) ||
		patch.Theme != nil && !slices.Contains([]string{"system", "light", "dark"}, *patch.Theme) {
		return core.Preferences{}, apperrors.ErrInvalidArgument
	}
	if zone := patch.Timezone; zone != nil && *zone != "auto" {
		if *zone == "" || *zone == "Local" || len(*zone) > 128 {
			return core.Preferences{}, apperrors.ErrInvalidArgument
		}
		if _, err := time.LoadLocation(*zone); err != nil {
			return core.Preferences{}, apperrors.ErrInvalidArgument
		}
	}
	return s.repo.Update(ctx, p.ID, patch)
}

func (s *Service) Search(
	ctx context.Context,
	actor, org uuid.UUID,
	email string,
) ([]core.Card, error) {
	if !validEmail(email) || org == uuid.Nil {
		return nil, apperrors.ErrInvalidArgument
	}
	if err := s.acl.Check(ctx, actor, org, SearchUsers); err != nil {
		return nil, err
	}
	cards := []core.Card{}
	// Do not truncate before checking membership. An address need not be unique.
	after := uuid.Nil
	for {
		ids, err := s.repo.Candidates(ctx, email, after)
		if err != nil {
			return nil, err
		}
		if len(ids) == 0 {
			break
		}
		page, err := s.cards(ctx, actor, org, SearchUsers, ids)
		if err != nil {
			return nil, err
		}
		cards = append(cards, page...)
		if len(ids) < 100 {
			break
		}
		after = ids[len(ids)-1]
	}
	return cards, nil
}

func (s *Service) Cards(
	ctx context.Context,
	actor, org uuid.UUID,
	ids []uuid.UUID,
) ([]core.Card, error) {
	if len(ids) == 0 || len(ids) > 100 || org == uuid.Nil {
		return nil, apperrors.ErrInvalidArgument
	}
	return s.cards(ctx, actor, org, ReadMembers, ids)
}

func (s *Service) cards(
	ctx context.Context,
	actor, org uuid.UUID,
	perm string,
	ids []uuid.UUID,
) ([]core.Card, error) {
	allowed, err := s.acl.Filter(ctx, actor, org, perm, ids)
	if err != nil {
		return nil, err
	}
	for _, id := range allowed {
		if !slices.Contains(ids, id) {
			return nil, apperrors.ErrAccessUnavailable
		}
	}
	if len(allowed) == 0 {
		return []core.Card{}, nil
	}
	return s.repo.Cards(ctx, allowed)
}
