package server

import (
	"bfx/internal"
	"bfx/internal/store"
	"context"
	"math"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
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
	api := &apiHandler{cfg: b, store: st, passes: newPassStore()}
	limiter := newRateLimiter(b.RateLimitPerMinute)
	apiChain := makeMiddlewareChain(
		b.AddLogger,
		deviceContextHandler,
		api.sessionContextHandler,
		loggingHandler,
		limiter.wrap,
	)
	uploadChain := makeMiddlewareChain(
		b.AddLogger,
		deviceContextHandler,
		api.sessionContextHandler,
		loggingHandler,
		requireSessionHandler,
		limiter.wrap,
	)
	mux.Handle("/healthz", loggingChain(http.HandlerFunc(healthzHandler)))
	mux.Handle("GET /api/info", apiChain(http.HandlerFunc(api.infoHandler)))
	mux.Handle("GET /api/qr.png", apiChain(http.HandlerFunc(api.qrHandler)))
	mux.Handle("POST /api/passcode", apiChain(http.HandlerFunc(api.generatePasscodeHandler)))
	mux.Handle(
		"POST /api/passcode/heartbeat",
		apiChain(http.HandlerFunc(api.heartbeatPasscodeHandler)),
	)
	mux.Handle("POST /api/passcode/verify", apiChain(http.HandlerFunc(api.verifyPasscodeHandler)))
	mux.Handle("GET /api/session", apiChain(http.HandlerFunc(api.sessionHandler)))
	mux.Handle("POST /api/upload", uploadChain(http.HandlerFunc(api.uploadHandler)))
	mux.Handle("/", loggingChain(http.HandlerFunc(fallbackHandler)))
	return mux
}

type sessionKey struct{}

type deviceKey struct{}

func deviceIDFromContext(ctx context.Context) string {
	id, _ := ctx.Value(deviceKey{}).(string)
	return id
}

func validDeviceID(id string) bool {
	if len(id) < 8 || len(id) > 64 {
		return false
	}
	for _, ch := range id {
		if (ch < 'a' || ch > 'z') && (ch < 'A' || ch > 'Z') &&
			(ch < '0' || ch > '9') && ch != '-' && ch != '_' {
			return false
		}
	}
	return true
}

func deviceContextHandler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if id := r.Header.Get("X-Device-Id"); validDeviceID(id) {
			r = r.WithContext(context.WithValue(r.Context(), deviceKey{}, id))
		}
		next.ServeHTTP(w, r)
	})
}

func sessionFromContext(ctx context.Context) *sessionRecord {
	rec, _ := ctx.Value(sessionKey{}).(*sessionRecord)
	return rec
}

func sessionIDFromContext(ctx context.Context) string {
	if rec := sessionFromContext(ctx); rec != nil {
		return rec.shortID
	}
	return ""
}

func (h *apiHandler) sessionContextHandler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if token != "" && token != r.Header.Get("Authorization") {
			if rec := h.passes.lookup(token); rec != nil {
				r = r.WithContext(context.WithValue(r.Context(), sessionKey{}, rec))
			}
		}
		next.ServeHTTP(w, r)
	})
}

func requireSessionHandler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if sessionFromContext(r.Context()) == nil {
			writeJSON(w, http.StatusUnauthorized, map[string]any{errorKey: passRequiredKey})
			return
		}
		next.ServeHTTP(w, r)
	})
}

type rateLimiter struct {
	mu          sync.Mutex
	limit       int
	windowStart time.Time
	counts      map[string]int
}

func newRateLimiter(limit int) *rateLimiter {
	return &rateLimiter{limit: limit, windowStart: time.Now(), counts: make(map[string]int)}
}

func (l *rateLimiter) allow(key string) (bool, time.Duration) {
	if l.limit <= 0 {
		return true, 0
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	if now.Sub(l.windowStart) >= time.Minute {
		l.windowStart = now
		l.counts = make(map[string]int)
	}
	l.counts[key]++
	if l.counts[key] > l.limit {
		return false, time.Until(l.windowStart.Add(time.Minute))
	}
	return true, 0
}

func clientIP(remoteAddr string) string {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err == nil {
		return host
	}
	return remoteAddr
}

func (l *rateLimiter) wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := sessionIDFromContext(r.Context())
		if key == "" {
			key = clientIP(r.RemoteAddr)
		}
		allowed, retryAfter := l.allow(key)
		if !allowed {
			seconds := int(math.Ceil(retryAfter.Seconds()))
			if seconds < 1 {
				seconds = 1
			}
			w.Header().Set("Retry-After", strconv.Itoa(seconds))
			writeJSON(w, http.StatusTooManyRequests, map[string]any{errorKey: "rate_limited"})
			return
		}
		next.ServeHTTP(w, r)
	})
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
		fields := []zap.Field{
			zap.String("method", r.Method),
			zap.String("url", r.URL.Path),
			zap.Int("status", recorder.statusCode),
			zap.Float64("duration (us)", float64(duration.Round(time.Microsecond))),
		}
		if id := sessionIDFromContext(r.Context()); id != "" {
			fields = append(fields, zap.String(sessionField, id))
		}
		if id := deviceIDFromContext(r.Context()); id != "" {
			fields = append(fields, zap.String("device", id))
		}
		internal.FromContext(r.Context()).Info("http", fields...)
	})
}
