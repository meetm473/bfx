package internal

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"

	"go.uber.org/zap"
)

const (
	DefaultServerPort         uint16 = 6173
	DefaultMaxUploadBytes     int64  = 20 * 1024 * 1024
	DefaultAdvertiseHost      string = "" // empty means auto-detect
	DefaultRateLimitPerMinute        = 60
)

// DefaultRoot returns ~/bfx/data, or bfx/data if there is no home directory.
func DefaultRoot() string {
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, "bfx", "data")
	}
	return filepath.Join("bfx", "data")
}

// DefaultConfig returns a BfxConfig with default values.
func DefaultConfig() *BfxConfig {
	return &BfxConfig{
		ServerPort:         DefaultServerPort,
		Root:               DefaultRoot(),
		MaxUploadBytes:     DefaultMaxUploadBytes,
		AdvertiseHost:      DefaultAdvertiseHost,
		RateLimitPerMinute: DefaultRateLimitPerMinute,
	}
}

type BfxConfig struct {
	ServerPort         uint16
	Root               string
	MaxUploadBytes     int64
	AdvertiseHost      string
	RateLimitPerMinute int
	logger             *zap.Logger
}

func (b *BfxConfig) Validate() error {
	if b.ServerPort < 1023 {
		return fmt.Errorf("serverPort is out of valid range")
	}
	if b.Root == "" {
		return fmt.Errorf("root must not be empty")
	}
	if b.MaxUploadBytes <= 0 {
		return fmt.Errorf("max upload bytes must be positive")
	}
	if b.RateLimitPerMinute < 0 {
		return fmt.Errorf("rate limit per minute must not be negative")
	}
	return nil
}

func (b *BfxConfig) SetLogger(l *zap.Logger) {
	if l != nil {
		b.logger = l
	} else {
		b.logger = zap.NewNop()
	}
}

func (b *BfxConfig) GetLogger() (l *zap.Logger) {
	return b.logger
}

// AddLogger injects the logger into the request context.
func (b *BfxConfig) AddLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := context.WithValue(r.Context(), CtxKey{}, b.logger)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
