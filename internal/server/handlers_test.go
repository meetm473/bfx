package server

import (
	"bfx/internal"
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
	if _, ok := body["destination"]; ok {
		t.Errorf("destination = %v, want field absent", body["destination"])
	}
	if body["max_upload_bytes"] != float64(1024) {
		t.Errorf("max_upload_bytes = %v", body["max_upload_bytes"])
	}
}

func TestBrowseHandler(t *testing.T) {
	h := testHandler(t)

	req := httptest.NewRequest(http.MethodGet, "/api/browse", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("browse status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got := strings.TrimSpace(rec.Body.String()); got != "[]" {
		t.Errorf("browse body = %q, want %q", got, "[]")
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, uploadRequest(t, "photo.jpg", "data"))
	if rec.Code != http.StatusCreated {
		t.Fatalf(
			"upload status = %d, want %d (body: %s)",
			rec.Code,
			http.StatusCreated,
			rec.Body.String(),
		)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/browse", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("browse status = %d, want %d", rec.Code, http.StatusOK)
	}
	var files []struct {
		Name string `json:"name"`
		Size int64  `json:"size"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &files); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if len(files) != 1 || files[0].Name != "photo.jpg" || files[0].Size != 4 {
		t.Errorf("browse files = %+v, want [{photo.jpg 4}]", files)
	}
}

func uploadRequest(t *testing.T, filename, content string) *http.Request {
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
	return req
}

func TestUploadHandler(t *testing.T) {
	h := testHandler(t)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, uploadRequest(t, "photo.jpg", "data"))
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
	h.ServeHTTP(rec, uploadRequest(t, "big.bin", strings.Repeat("x", 1025)))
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
