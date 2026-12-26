package logger

import (
	"fmt"
	"reflect"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

// Level identifies a logging severity without exposing the backend implementation.
type Level string

const (
	DebugLevel Level = "debug"
	InfoLevel  Level = "info"
	WarnLevel  Level = "warn"
	ErrorLevel Level = "error"
)

func (l Level) zapLevel() zapcore.Level {
	switch l {
	case DebugLevel:
		return zapcore.DebugLevel
	case WarnLevel:
		return zapcore.WarnLevel
	case ErrorLevel:
		return zapcore.ErrorLevel
	default:
		return zapcore.InfoLevel
	}
}

type LoggedEntry struct {
	Level      Level
	LoggerName string
	Message    string
	Context    []any
	Stack      string
	context    map[string]any
}

func (e LoggedEntry) ContextMap() map[string]any {
	return e.context
}

// ObservedLogs stores and filters logs produced by NewObserver.
type ObservedLogs struct {
	source    *observer.ObservedLogs
	predicate func(observer.LoggedEntry) bool
}

// NewObserver returns an in-memory logger and observer for tests.
func NewObserver(level Level) (Logger, *ObservedLogs) {
	core, logs := observer.New(level.zapLevel())
	return wrapZap(zap.New(core)), &ObservedLogs{source: logs}
}

func (l *ObservedLogs) All() []LoggedEntry {
	entries := l.source.All()
	result := make([]LoggedEntry, 0, len(entries))
	for _, entry := range entries {
		if l.predicate != nil && !l.predicate(entry) {
			continue
		}
		context := entry.ContextMap()
		result = append(result, LoggedEntry{
			Level:      Level(entry.Level.String()),
			LoggerName: entry.LoggerName,
			Message:    entry.Message,
			Context:    make([]any, len(entry.Context)),
			Stack:      entry.Stack,
			context:    context,
		})
	}
	return result
}

func (l *ObservedLogs) Len() int {
	return len(l.All())
}

func (l *ObservedLogs) FilterMessage(message string) *ObservedLogs {
	return l.withFilter(func(entry observer.LoggedEntry) bool {
		return entry.Message == message
	})
}

func (l *ObservedLogs) FilterLevelExact(level Level) *ObservedLogs {
	return l.withFilter(func(entry observer.LoggedEntry) bool {
		return entry.Level == level.zapLevel()
	})
}

func (l *ObservedLogs) FilterField(key string, value any) *ObservedLogs {
	return l.withFilter(func(entry observer.LoggedEntry) bool {
		actual, ok := entry.ContextMap()[key]
		return ok && reflect.DeepEqual(actual, value)
	})
}

func (l *ObservedLogs) withFilter(next func(observer.LoggedEntry) bool) *ObservedLogs {
	previous := l.predicate
	return &ObservedLogs{
		source: l.source,
		predicate: func(entry observer.LoggedEntry) bool {
			return (previous == nil || previous(entry)) && next(entry)
		},
	}
}

func (e LoggedEntry) String() string {
	return fmt.Sprintf("%s %s: %s", e.Level, e.LoggerName, e.Message)
}
