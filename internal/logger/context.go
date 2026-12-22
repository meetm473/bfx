package logger

import (
	"context"

	"go.uber.org/zap"
)

type ctxKey struct{}

// Returns a new context carrying the provided logger
func WithContext(ctx context.Context, l *zap.Logger) context.Context {
	return context.WithValue(ctx, ctxKey{}, l)
}

// Retrieves the logger from context; faling back to a no-op logger
func FromContext(ctx context.Context) *zap.Logger {
	if l, ok := ctx.Value(ctxKey{}).(*zap.Logger); ok && l != nil {
		return l
	}
	return zap.NewNop()
}
