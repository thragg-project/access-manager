package server

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
	echomiddleware "github.com/oapi-codegen/echo-middleware"

	apperrors "github.com/thragg-project/access-manager/internal/errors"
	"github.com/thragg-project/access-manager/internal/server/gen"
	"github.com/thragg-project/access-manager/internal/server/gen/internalapi"
	"github.com/thragg-project/access-manager/internal/server/handlers"
	"github.com/thragg-project/access-manager/internal/services"
)

func NewAPI(s *services.Service, surface Surface, log *slog.Logger) (*echo.Echo, error) {
	e := echo.New()
	e.HideBanner = true
	e.HidePort = true
	e.HTTPErrorHandler = errorHandler(log)
	public, err := gen.GetSwagger()
	if err != nil {
		return nil, err
	}
	internal, err := internalapi.GetSwagger()
	if err != nil {
		return nil, err
	}
	e.Use(middleware.RequestLoggerWithConfig(middleware.RequestLoggerConfig{
		LogMethod: true, LogRoutePath: true, LogStatus: true, LogLatency: true, HandleError: true,
		LogValuesFunc: func(c echo.Context, v middleware.RequestLoggerValues) error {
			log.InfoContext(
				c.Request().Context(),
				"http request",
				slog.String("method", v.Method),
				slog.String("route", v.RoutePath),
				slog.Int("status", v.Status),
				slog.Duration("latency", v.Latency),
			)
			return nil
		},
	}))
	e.Use(middleware.RecoverWithConfig(middleware.RecoverConfig{DisablePrintStack: true}))
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			ctx, cancel := context.WithTimeout(c.Request().Context(), 10*time.Second)
			defer cancel()
			c.SetRequest(c.Request().WithContext(ctx))
			return next(c)
		}
	})
	e.Use(
		middleware.BodyLimit("256K"),
		surface.authorize(s),
	)
	handler := handlers.Handler{Service: s}
	// Each contract has a relative base URL. Its validator matches the full request URL.
	options := &echomiddleware.Options{SilenceServersWarning: true}
	publicGroup := e.Group(
		public.Servers[0].URL,
		echomiddleware.OapiRequestValidatorWithOptions(public, options),
	)
	internalGroup := e.Group(
		internal.Servers[0].URL,
		echomiddleware.OapiRequestValidatorWithOptions(internal, options),
	)
	gen.RegisterHandlers(publicGroup, handler)
	internalapi.RegisterHandlers(internalGroup, handler)
	return e, nil
}

func errorHandler(log *slog.Logger) echo.HTTPErrorHandler {
	return func(err error, c echo.Context) {
		if c.Response().Committed {
			return
		}
		status := http.StatusInternalServerError
		var he *echo.HTTPError
		switch {
		case errors.Is(err, apperrors.ErrInvalidArgument):
			status = http.StatusBadRequest
		case errors.Is(err, apperrors.ErrDenied):
			status = http.StatusForbidden
		case errors.Is(err, apperrors.ErrNotFound):
			status = http.StatusNotFound
		case errors.Is(err, apperrors.ErrConflict):
			status = http.StatusConflict
		case errors.Is(err, context.DeadlineExceeded):
			status = http.StatusServiceUnavailable
		case errors.As(err, &he):
			status = he.Code
		}
		if status >= 500 {
			log.ErrorContext(
				c.Request().Context(),
				"request failed",
				slog.Int("status", status),
				slog.Any("error", err),
			)
		}
		response := gen.Error{Message: http.StatusText(status)}
		if c.Path() == "/internal/v1/permissions/check" {
			denied := false
			response.Allowed = &denied
		}
		_ = c.JSON(status, response)
	}
}
