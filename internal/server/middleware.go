package server

import (
	"bfx/internal/logger"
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
		logger.FromContext(r.Context()).Info("http request",
			zap.String("method", r.Method),
			zap.String("url", r.URL.Path),
			zap.Int("status", recorder.statusCode),
			zap.Float64("duration (us)", float64(duration.Round(time.Microsecond))),
		)
	})
}

func healthzHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("OK")) //nolint:errcheck // final write for healthy
}

// Handler serves the embedded UI.
// Unknown GET paths use index.html so client-side routes work.
// func Handler() http.Handler {
// 	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
// 		if r.Method != http.MethodGet {
// 			http.NotFound(w, r)
// 			return
// 		}
// 		path := strings.TrimPrefix(r.URL.Path, "/")
// 		if path == "" {
// 			path = "index.html"
// 		}
// 		if info, err := fs.Stat(files, path); err == nil && !info.IsDir() {
// 			serveEmbedded(w, r, files, path)
// 			return
// 		}
// 		if _, err := fs.Stat(files, "index.html"); err != nil {
// 			http.Error(w, "UI not built. Run just build.", http.StatusNotFound)
// 			return
// 		}
// 		serveEmbedded(w, r, files, "index.html")
// 	})
// }

// func serveEmbedded(w http.ResponseWriter, r *http.Request, files fs.FS, name string) {
// 	f, err := files.Open(name)
// 	if err != nil {
// 		http.NotFound(w, r)
// 		return
// 	}
// 	defer f.Close()
// 	info, err := f.Stat()
// 	if err != nil || info.IsDir() {
// 		http.NotFound(w, r)
// 		return
// 	}
// 	rs, ok := f.(io.ReadSeekCloser)
// 	if !ok {
// 		http.NotFound(w, r)
// 		return
// 	}
// 	http.ServeContent(w, r, info.Name(), info.ModTime(), rs)
// }
