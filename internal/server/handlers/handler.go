package handlers

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/google/uuid"
	"github.com/labstack/echo/v4"

	"github.com/thragg-project/user-manager/internal/core"
	apperrors "github.com/thragg-project/user-manager/internal/errors"
	"github.com/thragg-project/user-manager/internal/server/gen"
	"github.com/thragg-project/user-manager/internal/server/gen/internalapi"
	"github.com/thragg-project/user-manager/internal/services"
)

type Handler struct{ Service *services.Service }

const PrincipalKey = "authenticated-principal"

func actor(c echo.Context) core.Principal {
	p, _ := c.Get(PrincipalKey).(core.Principal)
	return p
}

func decode(c echo.Context, dst any) error {
	dec := json.NewDecoder(c.Request().Body)
	dec.DisallowUnknownFields()
	if dec.Decode(dst) != nil || !errors.Is(dec.Decode(new(any)), io.EOF) {
		return apperrors.ErrInvalidArgument
	}
	return nil
}

func reply(c echo.Context, v any, err error) error {
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, v)
}

func value[T any](p *T) T {
	if p == nil {
		var zero T
		return zero
	}
	return *p
}

func (h Handler) ResolvePrincipal(c echo.Context, params internalapi.ResolvePrincipalParams) error {
	var attrs *services.Attributes
	if c.Request().ContentLength != 0 {
		var body internalapi.Attributes
		if err := decode(c, &body); err != nil {
			return err
		}
		attrs = &services.Attributes{
			Name:          value(body.Name),
			Picture:       value(body.Picture),
			Email:         value(body.Email),
			EmailVerified: value(body.EmailVerified),
		}
	}
	i := core.Identity{
		IdentitySource:  params.XIdentitySource,
		ExternalSubject: params.XExternalSubject,
		Kind:            string(params.XPrincipalKind),
	}
	p, err := h.Service.Resolve(c.Request().Context(), i, attrs)
	return reply(c, p, err)
}

func (h Handler) GetMe(c echo.Context) error {
	me, err := h.Service.Me(c.Request().Context(), actor(c))
	return reply(c, me, err)
}

func (h Handler) RegisterPrincipal(c echo.Context) error {
	var body gen.Identity
	if err := decode(c, &body); err != nil {
		return err
	}
	p, err := h.Service.Register(
		c.Request().Context(),
		actor(c),
		core.Identity{
			IdentitySource:  body.IdentitySource,
			ExternalSubject: body.ExternalSubject,
			Kind:            string(body.Kind),
		},
	)
	return reply(c, p, err)
}

func (h Handler) SetPrincipal(c echo.Context, id uuid.UUID) error {
	var body gen.StatusChange
	if err := decode(c, &body); err != nil {
		return err
	}
	p, err := h.Service.SetPrincipal(c.Request().Context(), actor(c), id, body.Enabled)
	return reply(c, p, err)
}

func (h Handler) UpdatePreferences(c echo.Context) error {
	var body gen.PreferencesPatch
	if err := decode(c, &body); err != nil {
		return err
	}
	prefs, err := h.Service.Update(
		c.Request().Context(),
		actor(c),
		core.Changes{
			Locale:   (*string)(body.Locale),
			Theme:    (*string)(body.Theme),
			Timezone: body.Timezone,
		},
	)
	return reply(c, prefs, err)
}

func (h Handler) SearchUsers(c echo.Context, org uuid.UUID) error {
	var body gen.EmailSearch
	if err := decode(c, &body); err != nil {
		return err
	}
	cards, err := h.Service.Search(c.Request().Context(), actor(c).ID, org, string(body.Email))
	return reply(c, cards, err)
}

func (h Handler) GetUserCards(c echo.Context, org uuid.UUID) error {
	var body gen.CardRequest
	if err := decode(c, &body); err != nil {
		return err
	}
	cards, err := h.Service.Cards(c.Request().Context(), actor(c).ID, org, body.PrincipalIds)
	return reply(c, cards, err)
}
