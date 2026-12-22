package config

import (
	"bfx/internal/logger"
	"context"
	"fmt"
	"net/http"

	"go.uber.org/zap"
)

const (
	DefaultServerPort uint16 = 8080
)

type BfxConfig struct {
	ServerPort uint16
	logger     *zap.Logger
}

func (b BfxConfig) Validate() error {
	if b.ServerPort < 1023 {
		return fmt.Errorf("serverPort is out of valid range")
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

// Utility method to inject external logger into the response context
func (cfg BfxConfig) AddLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := context.WithValue(r.Context(), logger.LoggerCtxKey{}, cfg.logger)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
