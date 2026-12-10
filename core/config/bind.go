package config

import (
	"errors"
	"fmt"
	"reflect"
	"strings"

	"github.com/go-playground/validator/v10"
	"github.com/go-viper/mapstructure/v2"

	"github.com/go-mice/mice-framework/core/config/internal/loader"
)

// Bind decodes configuration under prefix (or root when prefix == "") into target
// using mapstructure and validates target with validator/v10 (fail-fast).
// Optional defaults are applied at the lowest precedence level (below YAML, ENV, and PropertySource).
func (l *Loader) Bind(prefix string, target any, defaults ...map[string]any) error {
	if target == nil {
		return errors.New("config: bind target must not be nil")
	}
	rv := reflect.ValueOf(target)
	if rv.Kind() != reflect.Pointer || rv.IsNil() || rv.Elem().Kind() != reflect.Struct {
		return errors.New("config: bind target must be a non-nil pointer to a struct")
	}
	prefix = strings.ToLower(strings.Trim(strings.TrimSpace(prefix), "."))

	l.mu.Lock()
	defer l.mu.Unlock()

	for _, defMap := range defaults {
		flat := make(map[string]any)
		loader.FlattenMap(prefix, defMap, flat)
		for k, val := range flat {
			l.v.SetDefault(k, val)
		}
	}
	for _, key := range collectStructKeys(prefix, rv.Elem().Type()) {
		if err := l.v.BindEnv(key); err != nil {
			return fmt.Errorf("config: bind env %q: %w", key, err)
		}
	}

	settings := l.resolvedSettings(prefix)
	decoder, err := mapstructure.NewDecoder(&mapstructure.DecoderConfig{
		Result:           target,
		TagName:          "mapstructure",
		WeaklyTypedInput: true,
		DecodeHook: mapstructure.ComposeDecodeHookFunc(
			mapstructure.StringToTimeDurationHookFunc(),
			mapstructure.StringToSliceHookFunc(","),
			mapstructure.TextUnmarshallerHookFunc(),
		),
	})
	if err != nil {
		return fmt.Errorf("config: create decoder for prefix %q: %w", prefix, err)
	}
	if err := decoder.Decode(settings); err != nil {
		return fmt.Errorf("config: decode prefix %q: %w", prefix, err)
	}
	if err := l.validate.Struct(target); err != nil {
		return formatValidationError(prefix, err)
	}
	return nil
}

// BindTyped is a generic helper that binds and validates configuration into a new T value.
func BindTyped[T any](loader *Loader, prefix string, defaults ...map[string]any) (T, error) {
	var cfg T
	if err := loader.Bind(prefix, &cfg, defaults...); err != nil {
		return cfg, err
	}
	return cfg, nil
}

func formatValidationError(prefix string, err error) error {
	var validationErrs validator.ValidationErrors
	if !errors.As(err, &validationErrs) {
		return fmt.Errorf("config: validation failed for prefix %q: %w", prefix, err)
	}
	msgs := make([]string, 0, len(validationErrs))
	for _, fe := range validationErrs {
		fieldPath := fe.Namespace()
		if fe.Param() != "" {
			msgs = append(msgs, fmt.Sprintf("%s failed %q (%s)", fieldPath, fe.Tag(), fe.Param()))
		} else {
			msgs = append(msgs, fmt.Sprintf("%s failed %q", fieldPath, fe.Tag()))
		}
	}
	return fmt.Errorf("config: validation failed for prefix %q: %s", prefix, strings.Join(msgs, "; "))
}
