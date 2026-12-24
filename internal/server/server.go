package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/thragg-project/access-manager/internal/heartbeat"
	"github.com/thragg-project/access-manager/internal/services"
	"github.com/thragg-project/access-manager/pkg/probes"
)

func httpServer(host string, port int, handler http.Handler) *http.Server {
	return &http.Server{
		Addr: net.JoinHostPort(host, strconv.Itoa(port)), Handler: handler,
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second,
		WriteTimeout: 20 * time.Second, IdleTimeout: 60 * time.Second,
	}
}

func RunServer(
	ctx context.Context,
	host string,
	port, internalPort, healthPort int,
	probes *probes.Probes,
	service *services.Service,
	log *slog.Logger,
) error {
	gateway, err := NewAPI(service, GatewayAPI, log)
	if err != nil {
		return err
	}
	internal, err := NewAPI(service, InternalAPI, log)
	if err != nil {
		return err
	}
	api := httpServer(host, port, gateway)
	checks := httpServer(host, internalPort, internal)
	health := heartbeat.NewProbesServer(host, healthPort, probes)
	health.ReadHeaderTimeout = 5 * time.Second
	probes.Heartbeat(ctx)
	ch := make(chan error, 3)
	go func() { ch <- api.ListenAndServe() }()
	go func() { ch <- checks.ListenAndServe() }()
	go func() { ch <- health.Start() }()
	log.InfoContext(
		ctx,
		"access manager started",
		slog.String("gateway", api.Addr),
		slog.String("internal", checks.Addr),
	)
	select {
	case <-ctx.Done():
	case cause := <-ch:
		if !errors.Is(cause, http.ErrServerClosed) {
			err = fmt.Errorf("serve: %w", cause)
		}
	}
	stop, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return errors.Join(err, api.Shutdown(stop), checks.Shutdown(stop), health.Shutdown(stop))
}
