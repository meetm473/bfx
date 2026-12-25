package server

import (
	"bfx/internal"
	"net/http"
	"net/http/httptest"
	"testing"
)

func limitedHandler(t *testing.T, limit int) http.Handler {
	t.Helper()
	cfg := internal.DefaultConfig()
	cfg.Root = t.TempDir()
	cfg.MaxUploadBytes = 1024
	cfg.AdvertiseHost = "192.168.1.10"
	cfg.RateLimitPerMinute = limit
	return routeRequests(cfg, newStore(cfg))
}

func getInfo(h http.Handler, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/api/info", nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestRateLimitByIP(t *testing.T) {
	h := limitedHandler(t, 2)
	for i := 0; i < 2; i++ {
		if rec := getInfo(h, ""); rec.Code != http.StatusOK {
			t.Fatalf("request %d = %d, want %d", i+1, rec.Code, http.StatusOK)
		}
	}
	rec := getInfo(h, "")
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("over-limit status = %d, want %d", rec.Code, http.StatusTooManyRequests)
	}
	if rec.Header().Get("Retry-After") == "" {
		t.Error("Retry-After header is empty, want seconds until window reset")
	}
}

func TestRateLimitBySession(t *testing.T) {
	h := limitedHandler(t, 2)
	first := generatePass(t, h).SessionToken
	second := generatePass(t, h).SessionToken

	for i := 0; i < 2; i++ {
		if rec := getInfo(h, first); rec.Code != http.StatusOK {
			t.Fatalf("first session request %d = %d, want %d", i+1, rec.Code, http.StatusOK)
		}
	}
	if rec := getInfo(h, first); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("first session over-limit = %d, want %d", rec.Code, http.StatusTooManyRequests)
	}
	if rec := getInfo(h, second); rec.Code != http.StatusOK {
		t.Errorf("second session = %d, want %d (unaffected by first)", rec.Code, http.StatusOK)
	}
}

func TestHealthzOpenWithoutSession(t *testing.T) {
	h := limitedHandler(t, 2)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusOK {
		t.Errorf("healthz = %d, want %d", rec.Code, http.StatusOK)
	}
}

func TestDeviceIDContext(t *testing.T) {
	tests := []struct {
		name   string
		header string
		want   string
	}{
		{
			name:   "valid uuid",
			header: "123e4567-e89b-12d3-a456-426614174000",
			want:   "123e4567-e89b-12d3-a456-426614174000",
		},
		{name: "absent", want: ""},
		{name: "too short", header: "abc", want: ""},
		{name: "bad chars", header: "bad id!!xx", want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := "unset"
			handler := deviceContextHandler(
				http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					got = deviceIDFromContext(r.Context())
					w.WriteHeader(http.StatusOK)
				}),
			)
			req := httptest.NewRequest(http.MethodGet, "/api/info", nil)
			if tt.header != "" {
				req.Header.Set("X-Device-Id", tt.header)
			}
			handler.ServeHTTP(httptest.NewRecorder(), req)
			if got != tt.want {
				t.Errorf("device id = %q, want %q", got, tt.want)
			}
		})
	}
}
