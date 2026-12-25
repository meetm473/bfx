package server

import (
	"bfx/internal"
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"
)

var passcodeRe = regexp.MustCompile(`^\d{6}$`)

type passcodeGrant struct {
	Passcode     string `json:"passcode"`
	SessionToken string `json:"session_token"`
	ExpiresAt    string `json:"expires_at"`
}

func generateRequest() *http.Request {
	req := httptest.NewRequest(http.MethodPost, "/api/passcode", nil)
	req.RemoteAddr = "127.0.0.1:5555"
	return req
}

func generatePass(t *testing.T, h http.Handler) passcodeGrant {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, generateRequest())
	if rec.Code != http.StatusOK {
		t.Fatalf(
			"generate status = %d, want %d (body: %s)",
			rec.Code,
			http.StatusOK,
			rec.Body.String(),
		)
	}
	var grant passcodeGrant
	if err := json.Unmarshal(rec.Body.Bytes(), &grant); err != nil {
		t.Fatalf("decode generate body: %v", err)
	}
	return grant
}

func verifyRequest(t *testing.T, code string) *http.Request {
	t.Helper()
	body, err := json.Marshal(map[string]string{"passcode": code})
	if err != nil {
		t.Fatalf("marshal verify body: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/passcode/verify", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	return req
}

func wrongCode(code string) string {
	if code != "999999" {
		return "999999"
	}
	return "000000"
}

func TestGeneratePasscodeAnyRemote(t *testing.T) {
	h := testHandler(t)

	req := httptest.NewRequest(http.MethodPost, "/api/passcode", nil)
	req.RemoteAddr = "172.17.0.1:5555"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("remote status = %d, want %d (body: %s)",
			rec.Code, http.StatusOK, rec.Body.String())
	}
	var grant passcodeGrant
	if err := json.Unmarshal(rec.Body.Bytes(), &grant); err != nil {
		t.Fatalf("decode grant: %v", err)
	}
	if !passcodeRe.MatchString(grant.Passcode) {
		t.Errorf("passcode = %q, want 6 digits", grant.Passcode)
	}
	if grant.SessionToken == "" {
		t.Error("session_token is empty")
	}
	expiresAt, err := time.Parse(time.RFC3339, grant.ExpiresAt)
	if err != nil || !expiresAt.After(time.Now().Add(29*time.Minute)) {
		t.Errorf("expires_at = %q, want about 30 minutes out", grant.ExpiresAt)
	}
}

func TestGeneratorLeaseBlocksOtherDevices(t *testing.T) {
	h := testHandler(t)
	beat := func(device string) int {
		req := httptest.NewRequest(http.MethodPost, "/api/passcode/heartbeat", nil)
		req.Header.Set("X-Device-Id", device)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	if code := beat("device-a"); code != http.StatusOK {
		t.Fatalf("device-a heartbeat = %d, want %d", code, http.StatusOK)
	}
	if code := beat("device-b"); code != http.StatusConflict {
		t.Fatalf("device-b heartbeat = %d, want %d", code, http.StatusConflict)
	}

	req := generateRequest()
	req.Header.Set("X-Device-Id", "device-b")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("device-b generate = %d, want %d", rec.Code, http.StatusConflict)
	}
	if !strings.Contains(rec.Body.String(), "generator_busy") {
		t.Errorf("body = %s, want generator_busy", rec.Body.String())
	}

	req = generateRequest()
	req.Header.Set("X-Device-Id", "device-a")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf(
			"device-a generate = %d, want %d (body: %s)",
			rec.Code,
			http.StatusOK,
			rec.Body.String(),
		)
	}
}

func TestGeneratorLeaseExpires(t *testing.T) {
	s := newPassStore()
	now := time.Now()
	if _, ok := s.heartbeatAt(now, "device-a"); !ok {
		t.Fatal("first heartbeat not ok")
	}
	if _, ok := s.heartbeatAt(now.Add(time.Second), "device-b"); ok {
		t.Fatal("second device heartbeat ok, want busy")
	}
	if _, ok := s.heartbeatAt(now.Add(time.Second), "device-a"); !ok {
		t.Fatal("holder heartbeat not ok")
	}
	if _, ok := s.heartbeatAt(now.Add(generatorTTL+2*time.Second), "device-b"); !ok {
		t.Fatal("heartbeat after expiry not ok")
	}
}

func TestVerifyAndSessionUpload(t *testing.T) {
	h := testHandler(t)
	grant := generatePass(t, h)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, verifyRequest(t, wrongCode(grant.Passcode)))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong code status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
	if !strings.Contains(rec.Body.String(), "invalid_passcode") {
		t.Errorf("body = %s, want invalid_passcode", rec.Body.String())
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, verifyRequest(t, grant.Passcode))
	if rec.Code != http.StatusOK {
		t.Fatalf(
			"verify status = %d, want %d (body: %s)",
			rec.Code,
			http.StatusOK,
			rec.Body.String(),
		)
	}
	var verified struct {
		SessionToken string `json:"session_token"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &verified); err != nil {
		t.Fatalf("decode verify body: %v", err)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, verifyRequest(t, grant.Passcode))
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("reused code status = %d, want %d (single-use)", rec.Code, http.StatusUnauthorized)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/session", nil)
	req.Header.Set("Authorization", "Bearer "+verified.SessionToken)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"valid":true`) {
		t.Errorf("session probe = %d %s, want 200 valid", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, uploadRequest(t, "photo.jpg", "data", verified.SessionToken))
	if rec.Code != http.StatusCreated {
		t.Errorf(
			"upload with session = %d, want %d (body: %s)",
			rec.Code,
			http.StatusCreated,
			rec.Body.String(),
		)
	}
}

func TestUploadRequiresSession(t *testing.T) {
	h := testHandler(t)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, uploadRequest(t, "photo.jpg", "data", ""))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("upload without session = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
	if !strings.Contains(rec.Body.String(), "pass_required") {
		t.Errorf("body = %s, want pass_required", rec.Body.String())
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/session", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("session probe without token = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
}

func TestMultipleActivePasscodes(t *testing.T) {
	h := testHandler(t)
	first := generatePass(t, h)
	second := generatePass(t, h)

	for _, grant := range []passcodeGrant{first, second} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, verifyRequest(t, grant.Passcode))
		if rec.Code != http.StatusOK {
			t.Errorf("verify passcode %q = %d, want %d", grant.Passcode, rec.Code, http.StatusOK)
		}
	}
}

func TestExpiredPasscodeAndSession(t *testing.T) {
	cfg := internal.DefaultConfig()
	cfg.Root = t.TempDir()
	cfg.MaxUploadBytes = 1024
	cfg.AdvertiseHost = "192.168.1.10"
	api := &apiHandler{cfg: cfg, store: newStore(cfg), passes: newPassStore()}

	code, _, _, _, err := api.passes.generate("")
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	api.passes.mu.Lock()
	api.passes.passes[code].expiresAt = time.Now().Add(-time.Minute)
	api.passes.mu.Unlock()

	rec := httptest.NewRecorder()
	api.verifyPasscodeHandler(rec, verifyRequest(t, code))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expired pass verify = %d, want %d", rec.Code, http.StatusUnauthorized)
	}

	code, token, _, _, err := api.passes.generate("")
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	api.passes.mu.Lock()
	api.passes.sessions[token].expiresAt = time.Now().Add(-time.Minute)
	api.passes.mu.Unlock()
	_ = code

	req := httptest.NewRequest(http.MethodGet, "/api/session", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec = httptest.NewRecorder()
	api.sessionContextHandler(http.HandlerFunc(api.sessionHandler)).ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expired session probe = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
}
