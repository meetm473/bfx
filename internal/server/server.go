package server

import (
	"bfx/internal"
	"bfx/internal/store"
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"time"

	"go.uber.org/zap"
)

func newStore(b *internal.BfxConfig) *store.Store {
	return store.NewStore(b.Root, b.MaxUploadBytes)
}

func NewServer(b *internal.BfxConfig) *http.Server {
	// No read/write timeout: uploads have no fixed duration.
	return &http.Server{
		Addr:              ":" + strconv.Itoa(int(b.ServerPort)),
		Handler:           routeRequests(b, newStore(b)),
		ErrorLog:          zap.NewStdLog(b.GetLogger()),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       30 * time.Second,
	}
}

func RunServer(ctx context.Context, b *internal.BfxConfig) error {
	if err := newStore(b).EnsureRoot(); err != nil {
		return fmt.Errorf("create root folder: %w", err)
	}
	if _, err := store.Host(b.AdvertiseHost); err != nil {
		return fmt.Errorf("advertise host: %w", err)
	}
	//nolint:gosec // LAN server binds all interfaces by design
	listener, err := net.Listen("tcp", ":"+strconv.Itoa(int(b.ServerPort)))
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	srv := NewServer(b)

	errCh := make(chan error, 1)

	go func() {
		b.GetLogger().Info("starting server", zap.Int("serverPort", int(b.ServerPort)))
		if err := srv.Serve(listener); err != nil &&
			!errors.Is(err, http.ErrServerClosed) {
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
