package logger

import (
	"bytes"
	"fmt"
	"strings"
	"sync/atomic"
	"unicode/utf8"

	"go.uber.org/zap/buffer"
	"go.uber.org/zap/zapcore"
)

const (
	fieldRequestID    = "request_id"
	fieldContextScope = "context_scope"
	fieldProcess      = "process"

	defaultContextScope = "application-context"

	columnSeparator = " "
	fieldSeparator  = "  "

	levelWidth = 5

	initContextWidth = 34
	maxContextWidth  = 48

	sourceWidth = 20
)

var consoleBufPool = buffer.NewPool()

type columnWidths struct {
	context atomic.Int64
}

func newColumnWidths() *columnWidths {
	w := &columnWidths{}
	w.context.Store(initContextWidth)
	return w
}

func expandWidth(cur *atomic.Int64, visibleLen, maxCap int) int {
	target := visibleLen
	if target > maxCap {
		target = maxCap
	}
	for {
		w := int(cur.Load())
		if target <= w {
			return w
		}
		if cur.CompareAndSwap(int64(w), int64(target)) {
			return target
		}
	}
}

type consoleContextEncoder struct {
	zapcore.Encoder

	widths       *columnWidths
	timeLayout   string
	colorize     bool
	inNamespace  bool
	requestID    string
	contextScope string
	process      string
}

func newConsoleContextEncoder(cfg zapcore.EncoderConfig, timeLayout string, colorize bool) zapcore.Encoder {
	if timeLayout == "" {
		timeLayout = defaultTimeLayout
	}
	fieldsCfg := zapcore.EncoderConfig{
		LineEnding:     zapcore.DefaultLineEnding,
		EncodeTime:     cfg.EncodeTime,
		EncodeDuration: cfg.EncodeDuration,
	}
	if fieldsCfg.EncodeTime == nil {
		fieldsCfg.EncodeTime = zapcore.TimeEncoderOfLayout(timeLayout)
	}
	if fieldsCfg.EncodeDuration == nil {
		fieldsCfg.EncodeDuration = zapcore.StringDurationEncoder
	}

	return &consoleContextEncoder{
		Encoder:    zapcore.NewConsoleEncoder(fieldsCfg),
		widths:     newColumnWidths(),
		timeLayout: timeLayout,
		colorize:   colorize,
	}
}

func (e *consoleContextEncoder) Clone() zapcore.Encoder {
	return &consoleContextEncoder{
		Encoder:      e.Encoder.Clone(),
		widths:       e.widths,
		timeLayout:   e.timeLayout,
		colorize:     e.colorize,
		inNamespace:  e.inNamespace,
		requestID:    e.requestID,
		contextScope: e.contextScope,
		process:      e.process,
	}
}

func (e *consoleContextEncoder) OpenNamespace(key string) {
	e.inNamespace = true
	e.Encoder.OpenNamespace(key)
}

func (e *consoleContextEncoder) AddString(key, value string) {
	if !e.inNamespace {
		switch key {
		case fieldRequestID:
			if trimmed := strings.TrimSpace(value); trimmed != "" {
				e.requestID = trimmed
			}
			return
		case fieldContextScope:
			if trimmed := strings.TrimSpace(value); trimmed != "" {
				e.contextScope = trimmed
			}
			return
		case fieldProcess:
			if trimmed := strings.TrimSpace(value); trimmed != "" {
				e.process = trimmed
			}
		}
	}
	e.Encoder.AddString(key, value)
}

func (e *consoleContextEncoder) EncodeEntry(ent zapcore.Entry, fields []zapcore.Field) (*buffer.Buffer, error) {
	reqID := e.requestID
	ctxScope := e.contextScope
	proc := e.process

	filtered := fields
	copied := false
	for i, f := range fields {
		switch f.Key {
		case fieldRequestID:
			if v := extractStringField(f); v != "" {
				reqID = v
			}
			if !copied {
				filtered = make([]zapcore.Field, 0, len(fields)-1)
				filtered = append(filtered, fields[:i]...)
				copied = true
			}
		case fieldContextScope:
			if v := extractStringField(f); v != "" {
				ctxScope = v
			}
			if !copied {
				filtered = make([]zapcore.Field, 0, len(fields)-1)
				filtered = append(filtered, fields[:i]...)
				copied = true
			}
		case fieldProcess:
			if v := extractStringField(f); v != "" {
				proc = v
			}
			if copied {
				filtered = append(filtered, f)
			}
		default:
			if copied {
				filtered = append(filtered, f)
			}
		}
	}

	fieldsBuf, err := e.Encoder.EncodeEntry(zapcore.Entry{}, filtered)
	if err != nil {
		return nil, err
	}
	jsonFields := bytes.TrimSpace(fieldsBuf.Bytes())
	hasJSON := len(jsonFields) > 0 && !bytes.Equal(jsonFields, []byte("{}"))

	ctxTag := "[" + resolveContextID(reqID, ctxScope, proc) + "]"
	ctxW := expandWidth(&e.widths.context, utf8.RuneCountInString(ctxTag), maxContextWidth)

	source := []rune(formatSource(ent))
	if len(source) > sourceWidth {
		source = source[:sourceWidth]
	}

	out := consoleBufPool.Get()
	out.AppendTime(ent.Time, e.timeLayout)
	out.AppendString(columnSeparator)
	writeLevel(out, ent.Level, e.colorize)
	out.AppendString(columnSeparator)
	writePadded(out, ctxTag, ctxW)
	out.AppendString(columnSeparator)
	writePadded(out, string(source), sourceWidth)
	out.AppendString(columnSeparator)
	writePipe(out, ent.Level, e.colorize)
	out.AppendString(columnSeparator)

	if hasJSON {
		message := strings.TrimRight(ent.Message, " ")
		out.AppendString(message)
		if message != "" {
			out.AppendString(fieldSeparator)
		}
		_, _ = out.Write(jsonFields)
	} else {
		out.AppendString(strings.TrimRight(ent.Message, " "))
		trimTrailingSpaces(out)
	}

	fieldsBuf.Free()

	out.AppendByte('\n')
	if ent.Stack != "" {
		out.AppendString(ent.Stack)
		if !strings.HasSuffix(ent.Stack, "\n") {
			out.AppendByte('\n')
		}
	}
	return out, nil
}

func writeLevel(out *buffer.Buffer, lvl zapcore.Level, colorize bool) {
	text := lvl.CapitalString()
	padded := text
	if pad := levelWidth - len(text); pad > 0 {
		padded = text + strings.Repeat(" ", pad)
	}
	if !colorize {
		out.AppendString(padded)
		return
	}
	out.AppendString(levelColorCode(lvl))
	out.AppendString(padded)
	out.AppendString(ansiReset)
}

func writePipe(out *buffer.Buffer, lvl zapcore.Level, colorize bool) {
	if !colorize {
		out.AppendByte('|')
		return
	}
	out.AppendString(levelColorCode(lvl))
	out.AppendByte('|')
	out.AppendString(ansiReset)
}

func levelColorCode(lvl zapcore.Level) string {
	switch lvl {
	case zapcore.DebugLevel:
		return "\x1b[35m"
	case zapcore.InfoLevel:
		return "\x1b[32m"
	case zapcore.WarnLevel:
		return "\x1b[33m"
	default:
		return "\x1b[31m"
	}
}

func formatSource(ent zapcore.Entry) string {
	switch {
	case ent.LoggerName != "" && ent.Caller.Defined:
		return ent.LoggerName + " " + ent.Caller.TrimmedPath()
	case ent.LoggerName != "":
		return ent.LoggerName
	case ent.Caller.Defined:
		return ent.Caller.TrimmedPath()
	default:
		return ""
	}
}

func writePadded(out *buffer.Buffer, s string, width int) {
	out.AppendString(s)
	if pad := width - utf8.RuneCountInString(s); pad > 0 {
		for range pad {
			out.AppendByte(' ')
		}
	}
}

func trimTrailingSpaces(buf *buffer.Buffer) {
	b := buf.Bytes()
	n := len(b)
	for n > 0 && b[n-1] == ' ' {
		n--
	}
	if n < len(b) {
		buf.TrimNewline()
		trimmed := make([]byte, n)
		copy(trimmed, b[:n])
		buf.Reset()
		_, _ = buf.Write(trimmed)
	}
}

func resolveContextID(requestID, contextScope, process string) string {
	switch {
	case requestID != "":
		return requestID
	case contextScope != "":
		return contextScope
	case process != "":
		return process
	default:
		return defaultContextScope
	}
}

func extractStringField(f zapcore.Field) string {
	switch f.Type {
	case zapcore.StringType:
		return strings.TrimSpace(f.String)
	case zapcore.StringerType:
		if f.Interface != nil {
			return strings.TrimSpace(fmt.Sprint(f.Interface))
		}
	}
	return ""
}
