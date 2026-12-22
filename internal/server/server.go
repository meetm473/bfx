package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"bfx/internal/config"

	"go.uber.org/zap"
)

func routeRequests(cfg *config.BfxConfig) http.Handler {
	mux := http.NewServeMux()

	loggingChain := makeMiddlewareChain(cfg.AddLogger, loggingHandler)

	mux.Handle("GET /healthz", loggingChain(http.HandlerFunc(healthzHandler)))

	return mux
}

func NewServer(cfg *config.BfxConfig) *http.Server {
	return &http.Server{
		Addr:              ":" + strconv.Itoa(int(cfg.ServerPort)),
		Handler:           routeRequests(cfg),
		ReadHeaderTimeout: 200 * time.Millisecond,
		ReadTimeout:       1 * time.Second,
		WriteTimeout:      1 * time.Second,
		IdleTimeout:       30 * time.Second,
	}
}

func RunHttpServer(cfg *config.BfxConfig, ctx context.Context) error {
	srv := NewServer(cfg)

	errCh := make(chan error, 1)

	go func() {
		cfg.GetLogger().Info("starting server", zap.Int("serverPort", int(cfg.ServerPort)))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		return fmt.Errorf("server failed %w", err)
	case <-ctx.Done():
		cfg.GetLogger().Info("Shutdown signal received; draining connections")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		srv.Close()
		return fmt.Errorf("graceful shutdown failed: %w", err)
	}
	cfg.GetLogger().Info("Server stopped cleanly")
	return nil

}
