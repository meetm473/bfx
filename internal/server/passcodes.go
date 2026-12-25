package server

import (
	"bfx/internal"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"sync"
	"time"

	"go.uber.org/zap"
)

const (
	passcodeTTL  = 30 * time.Minute
	sessionTTL   = 30 * time.Minute
	generatorTTL = 45 * time.Second
)

type passRecord struct {
	expiresAt time.Time
}

type sessionRecord struct {
	passcode  string
	shortID   string
	expiresAt time.Time
}

type passStore struct {
	mu               sync.Mutex
	passes           map[string]*passRecord
	sessions         map[string]*sessionRecord
	generatorDevice  string
	generatorExpires time.Time
}

func newPassStore() *passStore {
	return &passStore{
		passes:   make(map[string]*passRecord),
		sessions: make(map[string]*sessionRecord),
	}
}

func (s *passStore) sweepLocked(now time.Time) {
	for code, rec := range s.passes {
		if !now.Before(rec.expiresAt) {
			delete(s.passes, code)
		}
	}
	for token, rec := range s.sessions {
		if !now.Before(rec.expiresAt) {
			delete(s.sessions, token)
		}
	}
	if !s.generatorExpires.IsZero() && !now.Before(s.generatorExpires) {
		s.generatorDevice = ""
		s.generatorExpires = time.Time{}
	}
}

func (s *passStore) claimGeneratorLocked(now time.Time, device string) bool {
	if s.generatorExpires.After(now) && s.generatorDevice != device {
		return false
	}
	s.generatorDevice = device
	s.generatorExpires = now.Add(generatorTTL)
	return true
}

func (s *passStore) heartbeatAt(now time.Time, device string) (time.Time, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sweepLocked(now)
	if !s.claimGeneratorLocked(now, device) {
		return time.Time{}, false
	}
	return s.generatorExpires, true
}

func mintToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func (s *passStore) mintSessionLocked(
	passcode string,
	now time.Time,
) (string, *sessionRecord, error) {
	token, err := mintToken()
	if err != nil {
		return "", nil, err
	}
	rec := &sessionRecord{
		passcode:  passcode,
		shortID:   token[:8],
		expiresAt: now.Add(sessionTTL),
	}
	s.sessions[token] = rec
	return token, rec, nil
}

func (s *passStore) generate(device string) (string, string, time.Time, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	s.sweepLocked(now)
	if !s.claimGeneratorLocked(now, device) {
		return "", "", time.Time{}, true, nil
	}

	var code string
	for {
		n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
		if err != nil {
			return "", "", time.Time{}, false, err
		}
		code = fmt.Sprintf("%06d", n)
		if _, exists := s.passes[code]; !exists {
			break
		}
	}
	s.passes[code] = &passRecord{expiresAt: now.Add(passcodeTTL)}

	token, rec, err := s.mintSessionLocked(code, now)
	if err != nil {
		delete(s.passes, code)
		return "", "", time.Time{}, false, err
	}
	return code, token, rec.expiresAt, false, nil
}

func (s *passStore) verify(code string) (string, *sessionRecord, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	s.sweepLocked(now)

	if _, exists := s.passes[code]; !exists {
		return "", nil, false, nil
	}
	delete(s.passes, code)

	token, rec, err := s.mintSessionLocked(code, now)
	if err != nil {
		return "", nil, false, err
	}
	return token, rec, true, nil
}

func (s *passStore) lookup(token string) *sessionRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sweepLocked(time.Now())
	return s.sessions[token]
}

func validPasscode(code string) bool {
	if len(code) != 6 {
		return false
	}
	for _, ch := range code {
		if ch < '0' || ch > '9' {
			return false
		}
	}
	return true
}

func (h *apiHandler) generatePasscodeHandler(w http.ResponseWriter, r *http.Request) {
	device := deviceIDFromContext(r.Context())
	code, token, expiresAt, busy, err := h.passes.generate(device)
	if err != nil {
		http.Error(w, "passcode unavailable", http.StatusInternalServerError)
		return
	}
	if busy {
		writeJSON(w, http.StatusConflict, map[string]any{errorKey: "generator_busy"})
		return
	}
	internal.FromContext(r.Context()).Info("passcode generated",
		zap.String(remoteField, r.RemoteAddr),
		zap.String("device", deviceIDFromContext(r.Context())),
	)
	writeJSON(w, http.StatusOK, map[string]any{
		"passcode":      code,
		"session_token": token,
		expiresAtKey:    expiresAt.Format(time.RFC3339),
	})
}

func (h *apiHandler) heartbeatPasscodeHandler(w http.ResponseWriter, r *http.Request) {
	device := deviceIDFromContext(r.Context())
	expiresAt, ok := h.passes.heartbeatAt(time.Now(), device)
	if !ok {
		writeJSON(w, http.StatusConflict, map[string]any{errorKey: "generator_busy"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		expiresAtKey: expiresAt.Format(time.RFC3339),
	})
}

func (h *apiHandler) verifyPasscodeHandler(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<10)
	var body struct {
		Passcode string `json:"passcode"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || !validPasscode(body.Passcode) {
		internal.FromContext(r.Context()).Info("passcode rejected",
			zap.String(remoteField, r.RemoteAddr),
			zap.String("device", deviceIDFromContext(r.Context())),
		)
		writeJSON(w, http.StatusUnauthorized, map[string]any{errorKey: "invalid_passcode"})
		return
	}
	token, rec, ok, err := h.passes.verify(body.Passcode)
	if err != nil {
		http.Error(w, "passcode unavailable", http.StatusInternalServerError)
		return
	}
	if !ok {
		internal.FromContext(r.Context()).Info("passcode rejected",
			zap.String(remoteField, r.RemoteAddr),
			zap.String("device", deviceIDFromContext(r.Context())),
		)
		writeJSON(w, http.StatusUnauthorized, map[string]any{errorKey: "invalid_passcode"})
		return
	}
	internal.FromContext(r.Context()).Info("passcode verified",
		zap.String(sessionField, rec.shortID),
		zap.String("device", deviceIDFromContext(r.Context())),
	)
	writeJSON(w, http.StatusOK, map[string]any{
		"session_token": token,
		expiresAtKey:    rec.expiresAt.Format(time.RFC3339),
	})
}

func (h *apiHandler) sessionHandler(w http.ResponseWriter, r *http.Request) {
	rec := sessionFromContext(r.Context())
	if rec == nil {
		writeJSON(w, http.StatusUnauthorized, map[string]any{errorKey: passRequiredKey})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"valid":      true,
		expiresAtKey: rec.expiresAt.Format(time.RFC3339),
	})
}
