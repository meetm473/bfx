package server

import (
	"bfx/internal"
	"bfx/internal/store"
	"bfx/internal/web"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/skip2/go-qrcode"
	"go.uber.org/zap"
)

const (
	errorKey        = "error"
	passRequiredKey = "pass_required"
	expiresAtKey    = "expires_at"
	sessionField    = "session"
	remoteField     = "remote"
)

type apiHandler struct {
	cfg    *internal.BfxConfig
	store  *store.Store
	passes *passStore
}

func advertiseURL(cfg *internal.BfxConfig, host string) string {
	return fmt.Sprintf("http://%s:%d/upload", host, cfg.ServerPort)
}

func qrContent(cfg *internal.BfxConfig, host string, pass string) string {
	content := advertiseURL(cfg, host)
	if validPasscode(pass) {
		content += "?pass=" + pass
	}
	return content
}

func advertiseHost(cfg *internal.BfxConfig, r *http.Request) (string, error) {
	if cfg.AdvertiseHost != "" {
		return cfg.AdvertiseHost, nil
	}
	if host := requestHost(r); host != "" {
		return host, nil
	}
	return store.PickHost()
}

func requestHost(r *http.Request) string {
	if r == nil {
		return ""
	}
	host := strings.TrimSpace(r.Host)
	if hostname, _, err := net.SplitHostPort(host); err == nil {
		host = hostname
	}
	host = strings.Trim(host, "[]")
	if host == "" || strings.EqualFold(host, "localhost") {
		return ""
	}
	if ip := net.ParseIP(host); ip != nil {
		if ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsUnspecified() {
			return ""
		}
		return host
	}
	if strings.ContainsAny(host, " \t/\\@:?#") {
		return ""
	}
	return strings.ToLower(host)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v) //nolint:errcheck // response write
}

func (h *apiHandler) infoHandler(w http.ResponseWriter, r *http.Request) {
	host, err := advertiseHost(h.cfg, r)
	if err != nil {
		http.Error(w, "advertise host unavailable", http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"advertise_url":    advertiseURL(h.cfg, host),
		"root":             h.cfg.Root,
		"max_upload_bytes": h.cfg.MaxUploadBytes,
		passRequiredKey:    true,
	})
}

func (h *apiHandler) qrHandler(w http.ResponseWriter, r *http.Request) {
	host, err := advertiseHost(h.cfg, r)
	if err != nil {
		http.Error(w, "advertise host unavailable", http.StatusInternalServerError)
		return
	}
	content := qrContent(h.cfg, host, r.URL.Query().Get("pass"))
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
	//nolint:gosec // PNG bytes; pass value is digits-only validated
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
		zap.String(sessionField, sessionIDFromContext(r.Context())),
		zap.String("device", deviceIDFromContext(r.Context())),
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
	if err != nil && filepath.Ext(path) == "" {
		f, err = web.DistFS().Open("index.html")
	}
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
