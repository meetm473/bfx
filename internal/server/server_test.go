package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHealthz(t *testing.T) {
	handler := routeRequests()

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	var got = rec.Body.Bytes()
	var want = "OK"
	if got == nil {
		t.Fatalf("got nothing, want: %s", want)
	}
	if string(got) != want {
		t.Fatalf("got %s, want %s", string(got), want)
	}
}
