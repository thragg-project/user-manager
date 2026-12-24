package server

import (
	"net/http"
	"strings"

	"github.com/labstack/echo/v4"

	"github.com/thragg-project/user-manager/internal/core"
	"github.com/thragg-project/user-manager/internal/server/handlers"
	"github.com/thragg-project/user-manager/internal/services"
)

type Surface int

const (
	GatewayAPI Surface = iota
	InternalAPI
)

// Both ports require the identity gateway as the authenticated mesh peer.
// Only the internal port accepts profile attributes from that gateway.
func (surface Surface) authorize(s *services.Service) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			public := strings.HasPrefix(c.Path(), "/api/v1/")
			internal := c.Path() == "/internal/v1/principals/resolve"
			allowed := public && surface == GatewayAPI || internal && surface == InternalAPI
			if !allowed {
				return echo.NewHTTPError(http.StatusNotFound)
			}
			h := c.Request().Header
			for _, key := range []string{"X-Identity-Source", "X-External-Subject", "X-Principal-Kind"} {
				if len(h.Values(key)) != 1 || strings.Contains(h.Get(key), ",") {
					return echo.NewHTTPError(http.StatusUnauthorized)
				}
			}
			if len(h.Values("X-Principal-Id")) != 0 || len(h.Values("X-Actor-Id")) != 0 {
				return echo.NewHTTPError(http.StatusBadRequest)
			}
			if public {
				identity := core.Identity{
					IdentitySource:  h.Get("X-Identity-Source"),
					ExternalSubject: h.Get("X-External-Subject"),
					Kind:            h.Get("X-Principal-Kind"),
				}
				p, err := s.Resolve(c.Request().Context(), identity, nil)
				if err != nil {
					return err
				}
				c.Set(handlers.PrincipalKey, p)
			}
			return next(c)
		}
	}
}
