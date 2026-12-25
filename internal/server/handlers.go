package server

import (
	"bfx/internal"
	"bfx/internal/store"
	"bfx/internal/web"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/skip2/go-qrcode"
	"go.uber.org/zap"
)

const version = "dev"

type apiHandler struct {
	cfg   *internal.BfxConfig
	store *store.Store
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v) //nolint:errcheck // response write
}

func (h *apiHandler) infoHandler(w http.ResponseWriter, _ *http.Request) {
	host, err := store.Host(h.cfg.AdvertiseHost)
	if err != nil {
		http.Error(w, "advertise host unavailable", http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"version":          version,
		"advertise_url":    fmt.Sprintf("http://%s:%d/upload", host, h.cfg.ServerPort),
		"root":             h.cfg.Root,
		"max_upload_bytes": h.cfg.MaxUploadBytes,
	})
}

func (h *apiHandler) qrHandler(w http.ResponseWriter, _ *http.Request) {
	host, err := store.Host(h.cfg.AdvertiseHost)
	if err != nil {
		http.Error(w, "advertise host unavailable", http.StatusInternalServerError)
		return
	}
	content := fmt.Sprintf("http://%s:%d/upload", host, h.cfg.ServerPort)
	qr, err := qrcode.New(content, qrcode.Medium)
	if err != nil {
		http.Error(w, "qr code unavailable", http.StatusInternalServerError)
		return
	}
	png, err := qr.PNG(512)
	if err != nil {
		http.Error(w, "qr code unavailable", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(png) //nolint:errcheck // response write
}

func (h *apiHandler) uploadHandler(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	// Headroom for multipart framing; the store enforces the exact limit.
	r.Body = http.MaxBytesReader(w, r.Body, h.cfg.MaxUploadBytes+1<<20)
	//nolint:gosec // body bounded by MaxBytesReader above
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			http.Error(w, "upload too large", http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, "invalid multipart form", http.StatusBadRequest)
		return
	}
	defer func() {
		if r.MultipartForm != nil {
			_ = r.MultipartForm.RemoveAll() //nolint:errcheck // cleanup
		}
	}()

	file, header, err := r.FormFile("file")
	if err != nil {
		http.Error(w, "missing file", http.StatusBadRequest)
		return
	}
	defer file.Close()

	upload, err := h.store.Save(header.Filename, file)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrTooLarge):
			http.Error(w, "upload too large", http.StatusRequestEntityTooLarge)
		case errors.Is(err, store.ErrInvalidName):
			http.Error(w, "invalid file", http.StatusBadRequest)
		default:
			http.Error(w, "upload failed", http.StatusInternalServerError)
		}
		return
	}
	internal.FromContext(r.Context()).Info("upload",
		zap.String("name", upload.Name),
		zap.Int64("size", upload.Size),
		zap.Duration("duration", time.Since(start)),
	)
	writeJSON(w, http.StatusCreated, upload)
}

func healthzHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
}

func fallbackHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}

	path := strings.TrimPrefix(r.URL.Path, "/")
	if path == "" || path == "upload" {
		path = "index.html"
	}

	f, err := web.DistFS().Open(path)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil || info.IsDir() {
		http.NotFound(w, r)
		return
	}

	rs, ok := f.(io.ReadSeekCloser)
	if !ok {
		http.NotFound(w, r)
		return
	}

	http.ServeContent(w, r, info.Name(), info.ModTime(), rs)
}
