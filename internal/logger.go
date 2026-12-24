package internal

import (
	"context"

	"go.uber.org/zap"
)

type CtxKey struct{}

// Returns a new context carrying the provided logger
func WithContext(ctx context.Context, l *zap.Logger) context.Context {
	return context.WithValue(ctx, CtxKey{}, l)
}

// Retrieves the logger from context; falling back to a no-op logger
func FromContext(ctx context.Context) *zap.Logger {
	if l, ok := ctx.Value(CtxKey{}).(*zap.Logger); ok && l != nil {
		return l
	}
	return zap.NewNop()
}
