package server

import (
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/labstack/echo/v4"

	"github.com/thragg-project/access-manager/internal/server/handlers"
)

// Istio admits only the trusted gateway on the public port. The gateway
// removes client-supplied actor headers and injects the resolved UUID.
type Surface int

const (
	GatewayAPI Surface = iota
	InternalAPI
)

func (surface Surface) authorize() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			public := strings.HasPrefix(c.Path(), "/api/v1/")
			internal := strings.HasPrefix(c.Path(), "/internal/v1/")
			allowed := public && surface == GatewayAPI || internal && surface == InternalAPI
			if !allowed {
				return echo.NewHTTPError(http.StatusNotFound)
			}
			header := c.Request().Header
			if len(header.Values("X-Actor-Id")) > 1 ||
				(public && len(header.Values("X-Actor-Id")) != 0) {
				return echo.NewHTTPError(http.StatusBadRequest)
			}
			if public {
				id, err := uuid.Parse(header.Get("X-Principal-Id"))
				if len(header.Values("X-Principal-Id")) != 1 || err != nil || id == uuid.Nil {
					return echo.NewHTTPError(http.StatusUnauthorized)
				}
				c.Set(handlers.PrincipalKey, id)
			}
			return next(c)
		}
	}
}
