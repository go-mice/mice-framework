package logger

import (
	"context"
	"fmt"
	"time"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

type zapLogger struct {
	inner             *zap.Logger
	contextTransforms []contextTransform
}

var _ Logger = (*zapLogger)(nil)

type contextTransform struct {
	kind   transformKind
	name   string
	fields []Field
}

type transformKind uint8

const (
	transformNamed transformKind = iota
	transformWith
	transformWithoutCaller
	transformWithoutStacktrace
)

func wrapZap(inner *zap.Logger) Logger {
	if inner == nil {
		inner = zap.NewNop()
	}
	return &zapLogger{inner: inner.WithOptions(zap.AddCallerSkip(1))}
}

func (l *zapLogger) Debug(ctx context.Context, message string, fields ...Field) {
	log := l.forContext(ctx)
	if wrapped, ok := log.(*zapLogger); ok {
		wrapped.inner.Debug(message, zapFields(fields)...)
		return
	}
	log.Debug(nil, message, fields...)
}

func (l *zapLogger) Info(ctx context.Context, message string, fields ...Field) {
	log := l.forContext(ctx)
	if wrapped, ok := log.(*zapLogger); ok {
		wrapped.inner.Info(message, zapFields(fields)...)
		return
	}
	log.Info(nil, message, fields...)
}

func (l *zapLogger) Warn(ctx context.Context, message string, fields ...Field) {
	log := l.forContext(ctx)
	if wrapped, ok := log.(*zapLogger); ok {
		wrapped.inner.Warn(message, zapFields(fields)...)
		return
	}
	log.Warn(nil, message, fields...)
}

func (l *zapLogger) Error(ctx context.Context, message string, fields ...Field) {
	log := l.forContext(ctx)
	if wrapped, ok := log.(*zapLogger); ok {
		wrapped.inner.Error(message, zapFields(fields)...)
		return
	}
	log.Error(nil, message, fields...)
}

func (l *zapLogger) Named(name string) Logger {
	return &zapLogger{
		inner:             l.inner.Named(name),
		contextTransforms: appendTransform(l.contextTransforms, contextTransform{kind: transformNamed, name: name}),
	}
}

func (l *zapLogger) With(fields ...Field) Logger {
	return &zapLogger{
		inner:             l.inner.With(zapFields(fields)...),
		contextTransforms: appendTransform(l.contextTransforms, contextTransform{kind: transformWith, fields: append([]Field(nil), fields...)}),
	}
}

func (l *zapLogger) WithoutCaller() Logger {
	return &zapLogger{
		inner:             l.inner.WithOptions(zap.WithCaller(false)),
		contextTransforms: appendTransform(l.contextTransforms, contextTransform{kind: transformWithoutCaller}),
	}
}

func (l *zapLogger) WithoutStacktrace() Logger {
	return &zapLogger{
		inner:             l.inner.WithOptions(zap.AddStacktrace(zapcore.FatalLevel + 1)),
		contextTransforms: appendTransform(l.contextTransforms, contextTransform{kind: transformWithoutStacktrace}),
	}
}

func (l *zapLogger) Sync() error {
	return l.inner.Sync()
}

func (l *zapLogger) forContext(ctx context.Context) Logger {
	contextLog, ok := fromContext(ctx)
	if !ok {
		return l
	}
	if wrapped, ok := contextLog.(*zapLogger); ok && wrapped == l {
		return l
	}
	for _, transform := range l.contextTransforms {
		switch transform.kind {
		case transformNamed:
			contextLog = contextLog.Named(transform.name)
		case transformWith:
			contextLog = contextLog.With(transform.fields...)
		case transformWithoutCaller:
			contextLog = contextLog.WithoutCaller()
		case transformWithoutStacktrace:
			contextLog = contextLog.WithoutStacktrace()
		}
	}
	return contextLog
}

func appendTransform(transforms []contextTransform, transform contextTransform) []contextTransform {
	result := make([]contextTransform, len(transforms)+1)
	copy(result, transforms)
	result[len(transforms)] = transform
	return result
}

func unwrapZap(log Logger) *zap.Logger {
	if wrapped, ok := log.(*zapLogger); ok {
		return wrapped.inner
	}
	return nil
}

func Nop() Logger {
	return wrapZap(zap.NewNop())
}

func (f Field) zapField() zap.Field {
	switch f.Kind() {
	case StringField:
		return zap.String(f.Key(), f.Value().(string))
	case StringsField:
		return zap.Strings(f.Key(), f.Value().([]string))
	case ByteStringField:
		return zap.ByteString(f.Key(), f.Value().([]byte))
	case IntField:
		return zap.Int(f.Key(), f.Value().(int))
	case Int64Field:
		return zap.Int64(f.Key(), f.Value().(int64))
	case BoolField:
		return zap.Bool(f.Key(), f.Value().(bool))
	case DurationField:
		return zap.Duration(f.Key(), f.Value().(time.Duration))
	case ErrorField:
		value, _ := f.Value().(error)
		return zap.Error(value)
	case StringerField:
		return zap.Stringer(f.Key(), f.Value().(fmt.Stringer))
	case NamespaceField:
		return zap.Namespace(f.Key())
	default:
		return zap.Any(f.Key(), f.Value())
	}
}

func zapFields(fields []Field) []zap.Field {
	if len(fields) == 0 {
		return nil
	}
	result := make([]zap.Field, len(fields))
	for i, field := range fields {
		result[i] = field.zapField()
	}
	return result
}
