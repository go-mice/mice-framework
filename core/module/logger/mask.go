package logger

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.uber.org/zap/buffer"
	"go.uber.org/zap/zapcore"

	"github.com/go-mice/mice-framework/core/config"
)

const redacted = "[REDACTED]"

func blacklistRules(entries []config.LogBlacklistEntry) (map[string]bool, error) {
	rules := make(map[string]bool, len(entries))
	for _, entry := range entries {
		id := strings.ToLower(strings.TrimSpace(entry.ID))
		if id == "" {
			return nil, errors.New("logger: blacklist id must not be empty")
		}
		if _, exists := rules[id]; exists {
			return nil, fmt.Errorf("logger: duplicate blacklist id %q", id)
		}
		rules[id] = entry.Strict
	}
	return rules, nil
}

func maskValue(value string, strict bool) string {
	if strict {
		return redacted
	}
	runes := []rune(value)
	if len(runes) <= 4 {
		return strings.Repeat("*", max(len(runes), 1))
	}
	return strings.Repeat("*", len(runes)-4) + string(runes[len(runes)-4:])
}

func lookupRule(rules map[string]bool, key string) (bool, bool) {
	key = strings.ToLower(key)
	if strict, ok := rules[key]; ok {
		return strict, true
	}
	// Zap may emit companion fields when encoding errors or panicking stringers.
	for _, suffix := range []string{"verbose", "causes", "error"} {
		if strings.HasSuffix(key, suffix) {
			if strict, ok := rules[strings.TrimSuffix(key, suffix)]; ok {
				return strict, true
			}
		}
	}
	return false, false
}

type maskObject struct {
	zapcore.ObjectEncoder
	rules      map[string]bool
	suppressed *bool
}

func (e maskObject) scalar(key string, value any) bool {
	if *e.suppressed {
		return true
	}
	strict, ok := lookupRule(e.rules, key)
	if !ok {
		return false
	}
	e.ObjectEncoder.AddString(key, maskValue(fmt.Sprint(value), strict))
	return true
}

func (e maskObject) opaque(key string) bool {
	if *e.suppressed {
		return true
	}
	if _, ok := lookupRule(e.rules, key); !ok {
		return false
	}
	e.ObjectEncoder.AddString(key, redacted)
	return true
}

func (e maskObject) AddString(k, v string) {
	if !e.scalar(k, v) {
		e.ObjectEncoder.AddString(k, v)
	}
}
func (e maskObject) AddByteString(k string, v []byte) {
	if !e.scalar(k, string(v)) {
		e.ObjectEncoder.AddByteString(k, v)
	}
}
func (e maskObject) AddBinary(k string, v []byte) {
	if !e.opaque(k) {
		e.ObjectEncoder.AddBinary(k, v)
	}
}
func (e maskObject) AddBool(k string, v bool) {
	if !e.scalar(k, v) {
		e.ObjectEncoder.AddBool(k, v)
	}
}
func (e maskObject) AddComplex128(k string, v complex128) {
	if !e.scalar(k, v) {
		e.ObjectEncoder.AddComplex128(k, v)
	}
}
func (e maskObject) AddComplex64(k string, v complex64) {
	if !e.scalar(k, v) {
		e.ObjectEncoder.AddComplex64(k, v)
	}
}
func (e maskObject) AddDuration(k string, v time.Duration) {
	if !e.scalar(k, v) {
		e.ObjectEncoder.AddDuration(k, v)
	}
}
func (e maskObject) AddFloat64(k string, v float64) {
	if !e.scalar(k, v) {
		e.ObjectEncoder.AddFloat64(k, v)
	}
}
func (e maskObject) AddFloat32(k string, v float32) {
	if !e.scalar(k, v) {
		e.ObjectEncoder.AddFloat32(k, v)
	}
}
func (e maskObject) AddInt(k string, v int) {
	if !e.scalar(k, v) {
		e.ObjectEncoder.AddInt(k, v)
	}
}
func (e maskObject) AddInt64(k string, v int64) {
	if !e.scalar(k, v) {
		e.ObjectEncoder.AddInt64(k, v)
	}
}
func (e maskObject) AddInt32(k string, v int32) {
	if !e.scalar(k, v) {
		e.ObjectEncoder.AddInt32(k, v)
	}
}
func (e maskObject) AddInt16(k string, v int16) {
	if !e.scalar(k, v) {
		e.ObjectEncoder.AddInt16(k, v)
	}
}
func (e maskObject) AddInt8(k string, v int8) {
	if !e.scalar(k, v) {
		e.ObjectEncoder.AddInt8(k, v)
	}
}
func (e maskObject) AddTime(k string, v time.Time) {
	if !e.scalar(k, v) {
		e.ObjectEncoder.AddTime(k, v)
	}
}
func (e maskObject) AddUint(k string, v uint) {
	if !e.scalar(k, v) {
		e.ObjectEncoder.AddUint(k, v)
	}
}
func (e maskObject) AddUint64(k string, v uint64) {
	if !e.scalar(k, v) {
		e.ObjectEncoder.AddUint64(k, v)
	}
}
func (e maskObject) AddUint32(k string, v uint32) {
	if !e.scalar(k, v) {
		e.ObjectEncoder.AddUint32(k, v)
	}
}
func (e maskObject) AddUint16(k string, v uint16) {
	if !e.scalar(k, v) {
		e.ObjectEncoder.AddUint16(k, v)
	}
}
func (e maskObject) AddUint8(k string, v uint8) {
	if !e.scalar(k, v) {
		e.ObjectEncoder.AddUint8(k, v)
	}
}
func (e maskObject) AddUintptr(k string, v uintptr) {
	if !e.scalar(k, v) {
		e.ObjectEncoder.AddUintptr(k, v)
	}
}

func (e maskObject) AddObject(k string, v zapcore.ObjectMarshaler) error {
	if e.opaque(k) {
		return nil
	}
	return e.ObjectEncoder.AddObject(k, maskMarshaler{v, e.rules})
}

func (e maskObject) AddArray(k string, v zapcore.ArrayMarshaler) error {
	if e.opaque(k) {
		return nil
	}
	return e.ObjectEncoder.AddArray(k, maskArrayMarshaler{v, e.rules})
}

func (e maskObject) AddReflected(k string, v any) error {
	if *e.suppressed {
		return nil
	}
	if strict, ok := lookupRule(e.rules, k); ok {
		if strict {
			e.ObjectEncoder.AddString(k, redacted)
			return nil
		}
		value, err := maskReflected(v, e.rules)
		if err != nil {
			e.ObjectEncoder.AddString(k, redacted)
			return err
		}
		switch value.(type) {
		case string, json.Number, bool:
			e.ObjectEncoder.AddString(k, maskValue(fmt.Sprint(value), false))
		default:
			e.ObjectEncoder.AddString(k, redacted)
		}
		return nil
	}
	value, err := maskReflected(v, e.rules)
	if err != nil {
		return err
	}
	return e.ObjectEncoder.AddReflected(k, value)
}

func (e maskObject) OpenNamespace(key string) {
	if e.opaque(key) {
		*e.suppressed = true
		return
	}
	e.ObjectEncoder.OpenNamespace(key)
}

type maskMarshaler struct {
	zapcore.ObjectMarshaler
	rules map[string]bool
}

func (m maskMarshaler) MarshalLogObject(e zapcore.ObjectEncoder) error {
	suppressed := false
	return m.ObjectMarshaler.MarshalLogObject(maskObject{e, m.rules, &suppressed})
}

type maskArrayMarshaler struct {
	zapcore.ArrayMarshaler
	rules map[string]bool
}

func (m maskArrayMarshaler) MarshalLogArray(e zapcore.ArrayEncoder) error {
	return m.ArrayMarshaler.MarshalLogArray(maskArray{e, m.rules})
}

type maskArray struct {
	zapcore.ArrayEncoder
	rules map[string]bool
}

func (e maskArray) AppendObject(v zapcore.ObjectMarshaler) error {
	return e.ArrayEncoder.AppendObject(maskMarshaler{v, e.rules})
}
func (e maskArray) AppendArray(v zapcore.ArrayMarshaler) error {
	return e.ArrayEncoder.AppendArray(maskArrayMarshaler{v, e.rules})
}
func (e maskArray) AppendReflected(v any) error {
	value, err := maskReflected(v, e.rules)
	if err != nil {
		return err
	}
	return e.ArrayEncoder.AppendReflected(value)
}

func maskReflected(v any, rules map[string]bool) (any, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, errors.New("logger: cannot encode reflected field")
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, errors.New("logger: cannot decode reflected field")
	}
	return maskTree(value, rules), nil
}

func maskTree(v any, rules map[string]bool) any {
	switch value := v.(type) {
	case map[string]any:
		for key, child := range value {
			if strict, ok := lookupRule(rules, key); ok {
				switch child.(type) {
				case string, json.Number, bool:
					value[key] = maskValue(fmt.Sprint(child), strict)
				default:
					value[key] = redacted
				}
			} else {
				value[key] = maskTree(child, rules)
			}
		}
	case []any:
		for i, child := range value {
			value[i] = maskTree(child, rules)
		}
	}
	return v
}

type maskEncoder struct {
	maskObject
	encoder zapcore.Encoder
}

func (e *maskEncoder) Clone() zapcore.Encoder {
	enc := e.encoder.Clone()
	suppressed := *e.suppressed
	return &maskEncoder{maskObject: maskObject{enc, e.rules, &suppressed}, encoder: enc}
}

func (e *maskEncoder) EncodeEntry(entry zapcore.Entry, fields []zapcore.Field) (*buffer.Buffer, error) {
	clone := e.Clone().(*maskEncoder)
	for _, field := range fields {
		field.AddTo(clone)
	}
	return clone.encoder.EncodeEntry(entry, nil)
}
