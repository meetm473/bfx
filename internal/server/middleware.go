package server

import (
	"bfx/internal/logger"
	"net/http"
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

func Logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()

		recorder := &statusRecorder{
			ResponseWriter: w,
			statusCode:     http.StatusOK,
		}

		next.ServeHTTP(recorder, r)

		duration := time.Since(start)
		logger.FromContext(r.Context()).Info("http request",
			zap.String("method", r.Method),
			zap.String("url", r.URL.Path),
			zap.Int("status", recorder.statusCode),
			zap.Float64("duration (us)", float64(duration.Round(time.Microsecond))),
		)
	})
}
