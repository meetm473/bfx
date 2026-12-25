package server

import (
	"bfx/internal"
	"bfx/internal/store"
	"net/http"
	"slices"
	"time"

	"go.uber.org/zap"
)

type statusRecorder struct {
	http.ResponseWriter
	statusCode int
}

func (sr *statusRecorder) WriteHeader(code int) {
	sr.statusCode = code
	sr.ResponseWriter.WriteHeader(code)
}

func routeRequests(b *internal.BfxConfig, st *store.Store) http.Handler {
	mux := http.NewServeMux()
	loggingChain := makeMiddlewareChain(b.AddLogger, loggingHandler)
	api := &apiHandler{cfg: b, store: st}
	mux.Handle("/healthz", loggingChain(http.HandlerFunc(healthzHandler)))
	mux.Handle("GET /api/info", loggingChain(http.HandlerFunc(api.infoHandler)))
	mux.Handle("GET /api/browse", loggingChain(http.HandlerFunc(api.browseHandler)))
	mux.Handle("POST /api/upload", loggingChain(http.HandlerFunc(api.uploadHandler)))
	mux.Handle("/", loggingChain(http.HandlerFunc(fallbackHandler)))
	return mux
}

type middlewareHandler func(http.Handler) http.Handler

func makeMiddlewareChain(handlers ...middlewareHandler) middlewareHandler {
	return func(final http.Handler) http.Handler {
		for _, handler := range slices.Backward(handlers) {
			final = handler(final)
		}
		return final
	}
}

func loggingHandler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()

		recorder := &statusRecorder{
			ResponseWriter: w,
			statusCode:     http.StatusOK,
		}

		next.ServeHTTP(recorder, r)

		duration := time.Since(start)
		internal.FromContext(r.Context()).Info("http",
			zap.String("method", r.Method),
			zap.String("url", r.URL.Path),
			zap.Int("status", recorder.statusCode),
			zap.Float64("duration (us)", float64(duration.Round(time.Microsecond))),
		)
	})
}
