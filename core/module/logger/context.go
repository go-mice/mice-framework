package logger

import (
	"context"
)

type loggerContextKey struct{}

func WithContext(ctx context.Context, log Logger) context.Context {
	if log == nil {
		return ctx
	}
	return context.WithValue(ctx, loggerContextKey{}, log)
}

func FromContext(ctx context.Context, fallback Logger) Logger {
	if log, ok := fromContext(ctx); ok {
		return log
	}
	if fallback != nil {
		return fallback
	}
	return Nop()
}

func fromContext(ctx context.Context) (Logger, bool) {
	if ctx != nil {
		if log, ok := ctx.Value(loggerContextKey{}).(Logger); ok && log != nil {
			return log, true
		}
	}
	return nil, false
}
