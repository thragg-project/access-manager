package server

import (
	"net/http"
	"strings"

	"github.com/labstack/echo/v4"

	"github.com/thragg-project/access-manager/internal/core"
	"github.com/thragg-project/access-manager/internal/server/handlers"
	"github.com/thragg-project/access-manager/internal/services"
)

// The mesh authenticates callers and restricts inbound routes. Each listener
// accepts only its own API surface, even if routing is misconfigured.
type Surface int

const (
	GatewayAPI Surface = iota
	InternalAPI
)

func (surface Surface) authorize(s *services.Service) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			path := c.Path()
			req := c.Request()
			gateway := strings.HasPrefix(path, "/api/v1/") ||
				path == "/internal/v1/principals/resolve"
			internal := strings.HasPrefix(path, "/internal/v1/") && !gateway
			allowed := gateway && surface == GatewayAPI || internal && surface == InternalAPI
			if !allowed {
				return echo.NewHTTPError(http.StatusNotFound)
			}
			if len(req.Header.Values("X-Actor-Id")) > 1 ||
				(gateway && len(req.Header.Values("X-Actor-Id")) != 0) {
				return echo.NewHTTPError(http.StatusBadRequest)
			}
			if gateway {
				for _, key := range []string{"X-Identity-Source", "X-External-Subject", "X-Principal-Kind"} {
					if len(req.Header.Values(key)) != 1 {
						return echo.NewHTTPError(http.StatusUnauthorized)
					}
				}
				if len(req.Header.Values("X-Principal-Id")) != 0 {
					return echo.NewHTTPError(http.StatusBadRequest)
				}
				principal, err := s.Resolve(req.Context(), core.Identity{
					IdentitySource:  req.Header.Get("X-Identity-Source"),
					ExternalSubject: req.Header.Get("X-External-Subject"),
					Kind:            req.Header.Get("X-Principal-Kind"),
				})
				if err != nil {
					return err
				}
				c.Set(handlers.PrincipalKey, principal)
			}
			return next(c)
		}
	}
}
