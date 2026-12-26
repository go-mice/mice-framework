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

	for path, defMap := range collectConfigDefaults(prefix, rv.Elem().Type()) {
		flat := make(map[string]any)
		loader.FlattenMap(path, defMap, flat)
		for k, val := range flat {
			l.v.SetDefault(k, val)
		}
	}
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

// BindRootTyped binds and validates one application-owned configuration tree.
// Subsequent typed bindings resolve matching sections from this canonical value.
func BindRootTyped[T any](loader *Loader, defaults ...map[string]any) (*T, error) {
	var cfg T
	if err := loader.Bind("", &cfg, defaults...); err != nil {
		return nil, err
	}
	loader.mu.Lock()
	if loader.root != nil {
		loader.mu.Unlock()
		return nil, errors.New("config: root configuration is already registered")
	}
	loader.root = &cfg
	loader.mu.Unlock()
	return &cfg, nil
}

// RootTyped returns the already-bound application configuration tree.
func RootTyped[T any](loader *Loader) (*T, error) {
	loader.mu.Lock()
	defer loader.mu.Unlock()
	cfg, ok := loader.root.(*T)
	if !ok {
		return nil, fmt.Errorf("config: registered root has type %T, want %T", loader.root, (*T)(nil))
	}
	return cfg, nil
}

// BindTyped is a generic helper that binds and validates configuration into a new T value.
func BindTyped[T any](loader *Loader, prefix string, defaults ...map[string]any) (T, error) {
	if cfg, ok, err := rootSection[T](loader, prefix); ok || err != nil {
		return cfg, err
	}
	if loader.hasRoot() {
		var zero T
		return zero, fmt.Errorf("config: root does not contain section %q", prefix)
	}
	var cfg T
	if err := loader.Bind(prefix, &cfg, defaults...); err != nil {
		return cfg, err
	}
	return cfg, nil
}

// ResolveTyped resolves a pointer to a section of the canonical root when one
// is registered, otherwise it binds and returns a standalone configuration.
func ResolveTyped[T any](loader *Loader, prefix string, defaults ...map[string]any) (*T, error) {
	if cfg, ok, err := rootSectionPointer[T](loader, prefix); ok || err != nil {
		return cfg, err
	}
	if loader.hasRoot() {
		return nil, fmt.Errorf("config: root does not contain section %q", prefix)
	}
	var cfg T
	if err := loader.Bind(prefix, &cfg, defaults...); err != nil {
		return nil, err
	}
	return &cfg, nil
}

func (l *Loader) hasRoot() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.root != nil
}

type defaultPropertiesProvider interface {
	DefaultProperties() map[string]any
}

func collectConfigDefaults(prefix string, typ reflect.Type) map[string]map[string]any {
	out := make(map[string]map[string]any)
	collectTypeDefaults(prefix, typ, out, make(map[reflect.Type]bool))
	return out
}

func collectTypeDefaults(prefix string, typ reflect.Type, out map[string]map[string]any, seen map[reflect.Type]bool) {
	for typ.Kind() == reflect.Pointer {
		typ = typ.Elem()
	}
	if typ.Kind() != reflect.Struct || seen[typ] {
		return
	}
	seen[typ] = true
	defer delete(seen, typ)
	if provider, ok := reflect.New(typ).Interface().(defaultPropertiesProvider); ok {
		out[prefix] = provider.DefaultProperties()
	} else if provider, ok := reflect.Zero(typ).Interface().(defaultPropertiesProvider); ok {
		out[prefix] = provider.DefaultProperties()
	}
	for i := 0; i < typ.NumField(); i++ {
		field := typ.Field(i)
		if !field.IsExported() {
			continue
		}
		name, squash := parseMapstructureTag(field, field.Tag.Get("mapstructure"))
		if name == "-" {
			continue
		}
		path := prefix
		if !squash {
			path = joinConfigPath(prefix, name)
		}
		collectTypeDefaults(path, field.Type, out, seen)
	}
}

func rootSection[T any](loader *Loader, prefix string) (T, bool, error) {
	var zero T
	loader.mu.Lock()
	defer loader.mu.Unlock()
	section, found, err := findRootSection(loader.root, prefix)
	if err != nil || !found {
		return zero, false, err
	}
	value, err := assignRootSection[T](section)
	return value, true, err
}

func rootSectionPointer[T any](loader *Loader, prefix string) (*T, bool, error) {
	loader.mu.Lock()
	defer loader.mu.Unlock()
	section, found, err := findRootSection(loader.root, prefix)
	if err != nil || !found {
		return nil, false, err
	}
	var target *T
	value := reflect.ValueOf(&target).Elem()
	sectionType := reflect.TypeOf((*T)(nil)).Elem()
	if section.Type().AssignableTo(sectionType) && section.CanAddr() {
		value.Set(section.Addr())
		return target, true, nil
	}
	return nil, true, fmt.Errorf("config: root section %q has type %s, want %s", prefix, section.Type(), sectionType)
}

func assignRootSection[T any](section reflect.Value) (T, error) {
	var zero T
	targetType := reflect.TypeOf((*T)(nil)).Elem()
	target := reflect.New(targetType).Elem()
	if section.Type().AssignableTo(targetType) {
		target.Set(section)
		return target.Interface().(T), nil
	}
	return zero, fmt.Errorf("config: root section has type %s, want %s", section.Type(), targetType)
}

func findRootSection(root any, prefix string) (reflect.Value, bool, error) {
	if root == nil {
		return reflect.Value{}, false, nil
	}
	value := reflect.ValueOf(root)
	for value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return reflect.Value{}, false, nil
		}
		value = value.Elem()
	}
	parts := splitConfigPath(prefix)
	for _, part := range parts {
		next, ok := findStructField(value, part)
		if !ok {
			return reflect.Value{}, false, nil
		}
		value = next
		for value.Kind() == reflect.Pointer {
			if value.IsNil() {
				return reflect.Value{}, false, nil
			}
			value = value.Elem()
		}
	}
	return value, true, nil
}

func findStructField(value reflect.Value, name string) (reflect.Value, bool) {
	for value.Kind() == reflect.Pointer {
		value = value.Elem()
	}
	if value.Kind() != reflect.Struct {
		return reflect.Value{}, false
	}
	typ := value.Type()
	for i := 0; i < typ.NumField(); i++ {
		fieldType := typ.Field(i)
		if !fieldType.IsExported() {
			continue
		}
		fieldName, squash := parseMapstructureTag(fieldType, fieldType.Tag.Get("mapstructure"))
		if fieldName == "-" {
			continue
		}
		if squash {
			if found, ok := findStructField(value.Field(i), name); ok {
				return found, true
			}
			continue
		}
		if fieldName == name {
			return value.Field(i), true
		}
	}
	return reflect.Value{}, false
}

func joinConfigPath(prefix, name string) string {
	if prefix == "" {
		return name
	}
	return prefix + "." + name
}

func splitConfigPath(prefix string) []string {
	prefix = strings.ToLower(strings.Trim(strings.TrimSpace(prefix), "."))
	if prefix == "" {
		return nil
	}
	return strings.Split(prefix, ".")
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
