package server

import (
	"net/http"
	"strconv"
	"time"

	"bfx/internal/config"
)

func routeRequests() http.Handler {
	mux := http.NewServeMux()

	loggingChain := makeMiddlewareChain(loggingHandler)

	mux.Handle("GET /healthz", loggingChain(http.HandlerFunc(healthzHandler)))

	return mux
}

func NewServer(cfg config.BfxConfig) *http.Server {
	return &http.Server{
		Addr:              ":" + strconv.Itoa(int(cfg.ServerPort)),
		Handler:           routeRequests(),
		ReadHeaderTimeout: 200 * time.Millisecond,
		ReadTimeout:       1 * time.Second,
		WriteTimeout:      1 * time.Second,
		IdleTimeout:       30 * time.Second,
	}
}
