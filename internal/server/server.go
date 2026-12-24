package server

import (
	"bfx/internal"
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"go.uber.org/zap"
)

func routeRequests(b *internal.BfxConfig) http.Handler {
	mux := http.NewServeMux()

	loggingChain := makeMiddlewareChain(b.AddLogger, loggingHandler)

	mux.Handle("GET /healthz", loggingChain(http.HandlerFunc(healthzHandler)))

	return mux
}

func NewServer(b *internal.BfxConfig) *http.Server {
	return &http.Server{
		Addr:              ":" + strconv.Itoa(int(b.ServerPort)),
		Handler:           routeRequests(b),
		ReadHeaderTimeout: 200 * time.Millisecond,
		ReadTimeout:       1 * time.Second,
		WriteTimeout:      1 * time.Second,
		IdleTimeout:       30 * time.Second,
	}
}

func RunServer(ctx context.Context, b *internal.BfxConfig) error {
	srv := NewServer(b)

	errCh := make(chan error, 1)

	go func() {
		b.GetLogger().Info("starting server", zap.Int("serverPort", int(b.ServerPort)))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		return fmt.Errorf("server failed %w", err)
	case <-ctx.Done():
		b.GetLogger().Info("Shutdown signal received; draining connections")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		srv.Close()
		return fmt.Errorf("graceful shutdown failed: %w", err)
	}
	b.GetLogger().Info("Server stopped cleanly")
	return nil
}
