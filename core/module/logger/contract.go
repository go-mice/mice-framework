package logger

import (
	"context"
	"fmt"
	"time"
)

// Logger is the logging contract exposed by the framework.
type Logger interface {
	Debug(context.Context, string, ...Field)
	Info(context.Context, string, ...Field)
	Warn(context.Context, string, ...Field)
	Error(context.Context, string, ...Field)
	Named(string) Logger
	With(...Field) Logger
	WithoutCaller() Logger
	WithoutStacktrace() Logger
	Sync() error
}

type FieldKind uint8

const (
	AnyField FieldKind = iota
	StringField
	StringsField
	ByteStringField
	IntField
	Int64Field
	BoolField
	DurationField
	ErrorField
	StringerField
	NamespaceField
)

// Field is an opaque structured logging field.
type Field struct {
	kind  FieldKind
	key   string
	value any
}

func Any(key string, value any) Field {
	return Field{kind: AnyField, key: key, value: value}
}

func String(key, value string) Field {
	return Field{kind: StringField, key: key, value: value}
}

func Strings(key string, value []string) Field {
	return Field{kind: StringsField, key: key, value: value}
}

func ByteString(key string, value []byte) Field {
	return Field{kind: ByteStringField, key: key, value: value}
}

func Int(key string, value int) Field {
	return Field{kind: IntField, key: key, value: value}
}

func Int64(key string, value int64) Field {
	return Field{kind: Int64Field, key: key, value: value}
}

func Bool(key string, value bool) Field {
	return Field{kind: BoolField, key: key, value: value}
}

func Duration(key string, value time.Duration) Field {
	return Field{kind: DurationField, key: key, value: value}
}

func Error(value error) Field {
	return Field{kind: ErrorField, value: value}
}

func Stringer(key string, value fmt.Stringer) Field {
	return Field{kind: StringerField, key: key, value: value}
}

func Namespace(key string) Field {
	return Field{kind: NamespaceField, key: key}
}

func (f Field) Kind() FieldKind { return f.kind }

func (f Field) Key() string { return f.key }

func (f Field) Value() any { return f.value }
