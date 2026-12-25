package server

import (
	"bfx/internal"
	"bfx/internal/store"
	"bfx/internal/web"
	"bytes"
	"encoding/json"
	"io/fs"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// testHandler uses a temp root and a fixed advertise host.
func testHandler(t *testing.T) http.Handler {
	t.Helper()
	root := t.TempDir()
	cfg := internal.DefaultConfig()
	cfg.Root = root
	cfg.MaxUploadBytes = 1024
	cfg.AdvertiseHost = "192.168.1.10"
	return routeRequests(cfg, newStore(cfg))
}

func TestInfoHandler(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/info", nil)
	rec := httptest.NewRecorder()
	testHandler(t).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body["advertise_url"] != "http://192.168.1.10:6173/upload" {
		t.Errorf("advertise_url = %v", body["advertise_url"])
	}
	if body["pass_required"] != true {
		t.Errorf("pass_required = %v, want true", body["pass_required"])
	}
	if _, ok := body["destination"]; ok {
		t.Errorf("destination = %v, want field absent", body["destination"])
	}
	if body["max_upload_bytes"] != float64(1024) {
		t.Errorf("max_upload_bytes = %v", body["max_upload_bytes"])
	}
}

func TestAdvertiseHost(t *testing.T) {
	tests := []struct {
		name        string
		configured  string
		requestHost string
		want        string
		fallback    bool // want the auto-detected host
	}{
		{
			name:        "configured wins",
			configured:  "10.0.0.5",
			requestHost: "192.168.1.242:6173",
			want:        "10.0.0.5",
		},
		{name: "request IP with port", requestHost: "192.168.1.242:6173", want: "192.168.1.242"},
		{name: "request IP without port", requestHost: "192.168.1.242", want: "192.168.1.242"},
		{name: "request hostname", requestHost: "My-Mac.local:6173", want: "my-mac.local"},
		{name: "localhost falls back", requestHost: "localhost:6173", fallback: true},
		{name: "loopback IP falls back", requestHost: "127.0.0.1:6173", fallback: true},
		{name: "loopback IPv6 falls back", requestHost: "[::1]:6173", fallback: true},
		{name: "empty falls back", requestHost: "", fallback: true},
		{name: "garbage falls back", requestHost: "bad host:6173", fallback: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := internal.DefaultConfig()
			cfg.AdvertiseHost = tt.configured
			req := httptest.NewRequest(http.MethodGet, "/api/info", nil)
			req.Host = tt.requestHost

			got, err := advertiseHost(cfg, req)
			if tt.fallback {
				want, wantErr := store.PickHost()
				if (err == nil) != (wantErr == nil) {
					t.Fatalf("advertiseHost error = %v, want PickHost error %v", err, wantErr)
				}
				if err == nil && got != want {
					t.Errorf("advertiseHost = %q, want auto-detected %q", got, want)
				}
				return
			}
			if err != nil {
				t.Fatalf("advertiseHost: %v", err)
			}
			if got != tt.want {
				t.Errorf("advertiseHost = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestInfoHandlerUsesRequestHost(t *testing.T) {
	cfg := internal.DefaultConfig()
	cfg.Root = t.TempDir()
	cfg.AdvertiseHost = ""
	h := routeRequests(cfg, newStore(cfg))

	req := httptest.NewRequest(http.MethodGet, "/api/info", nil)
	req.Host = "192.168.1.242:6173"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d (body: %s)", rec.Code, http.StatusOK, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body["advertise_url"] != "http://192.168.1.242:6173/upload" {
		t.Errorf(
			"advertise_url = %v, want http://192.168.1.242:6173/upload",
			body["advertise_url"],
		)
	}
}

func TestQRHandler(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/qr.png", nil)
	rec := httptest.NewRecorder()
	testHandler(t).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "image/png" {
		t.Errorf("Content-Type = %q, want image/png", ct)
	}
	if body := rec.Body.Bytes(); !bytes.HasPrefix(body, []byte{0x89, 'P', 'N', 'G'}) {
		t.Errorf("body = %q..., want PNG data", body[:min(8, len(body))])
	}
}

func TestQRContent(t *testing.T) {
	cfg := internal.DefaultConfig()
	if got := qrContent(
		cfg,
		"192.168.1.10",
		"012345",
	); got != "http://192.168.1.10:6173/upload?pass=012345" {
		t.Errorf("with pass = %q", got)
	}
	if got := qrContent(cfg, "192.168.1.10", ""); got != "http://192.168.1.10:6173/upload" {
		t.Errorf("without pass = %q", got)
	}
	if got := qrContent(cfg, "192.168.1.10", "12x"); got != "http://192.168.1.10:6173/upload" {
		t.Errorf("invalid pass = %q, want pass omitted", got)
	}
}

func hostSession(t *testing.T, h http.Handler) string {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/passcode", nil)
	req.RemoteAddr = "127.0.0.1:5555"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf(
			"generate status = %d, want %d (body: %s)",
			rec.Code,
			http.StatusOK,
			rec.Body.String(),
		)
	}
	var body struct {
		SessionToken string `json:"session_token"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode generate body: %v", err)
	}
	return body.SessionToken
}

func uploadRequest(t *testing.T, filename, content, token string) *http.Request {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	part, err := w.CreateFormFile("file", filename)
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	if _, err := part.Write([]byte(content)); err != nil {
		t.Fatalf("write form file: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/upload", &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	return req
}

func TestUploadHandler(t *testing.T) {
	h := testHandler(t)
	token := hostSession(t, h)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, uploadRequest(t, "photo.jpg", "data", token))
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d (body: %s)", rec.Code, http.StatusCreated, rec.Body.String())
	}
	var body struct {
		Name string `json:"name"`
		Size int64  `json:"size"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body.Name != "photo.jpg" || body.Size != 4 {
		t.Errorf("body = %+v, want photo.jpg size 4", body)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, uploadRequest(t, "big.bin", strings.Repeat("x", 1025), token))
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("oversize status = %d, want %d", rec.Code, http.StatusRequestEntityTooLarge)
	}
}

func TestHealthzHandler(t *testing.T) {
	rec := httptest.NewRecorder()
	healthzHandler(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}
	if got := strings.TrimSpace(rec.Body.String()); got != `{"status":"ok"}` {
		t.Errorf("body = %q, want %q", got, `{"status":"ok"}`)
	}
}

func TestHealthzMethodNotAllowed(t *testing.T) {
	rec := httptest.NewRecorder()
	testHandler(t).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/healthz", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusMethodNotAllowed)
	}
}

func TestFallbackHandler(t *testing.T) {
	// Use a real asset so the test survives hash changes.
	entries, err := fs.ReadDir(web.DistFS(), "assets")
	if err != nil {
		t.Fatalf("read embedded assets: %v", err)
	}
	if len(entries) == 0 {
		t.Fatal("no assets in embedded dist")
	}
	assetPath := "/assets/" + entries[0].Name()

	tests := []struct {
		name     string
		method   string
		path     string
		wantCode int
		wantBody string // substring the body must contain; empty skips the check
	}{
		{
			name:     "root serves index",
			method:   http.MethodGet,
			path:     "/",
			wantCode: http.StatusOK,
			wantBody: "<title>BFX</title>",
		},
		{
			name:     "upload serves index",
			method:   http.MethodGet,
			path:     "/upload",
			wantCode: http.StatusOK,
			wantBody: "<title>BFX</title>",
		},
		{name: "asset served", method: http.MethodGet, path: assetPath, wantCode: http.StatusOK},
		{
			name:     "unknown extensionless path serves index",
			method:   http.MethodGet,
			path:     "/nope",
			wantCode: http.StatusOK,
			wantBody: "<title>BFX</title>",
		},
		{
			name:     "missing file",
			method:   http.MethodGet,
			path:     "/nope.txt",
			wantCode: http.StatusNotFound,
		},
		{name: "directory", method: http.MethodGet, path: "/assets", wantCode: http.StatusNotFound},
		{
			name:     "traversal",
			method:   http.MethodGet,
			path:     "/../secret.txt",
			wantCode: http.StatusNotFound,
		},
		{name: "non-GET", method: http.MethodPost, path: "/", wantCode: http.StatusNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			fallbackHandler(rec, httptest.NewRequest(tt.method, tt.path, nil))
			if rec.Code != tt.wantCode {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantCode)
			}
			if tt.wantBody != "" && !strings.Contains(rec.Body.String(), tt.wantBody) {
				t.Errorf("body does not contain %q", tt.wantBody)
			}
			if tt.wantCode == http.StatusOK && rec.Body.Len() == 0 {
				t.Error("body is empty, want content")
			}
		})
	}
}
