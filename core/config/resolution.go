package config

import (
	"reflect"
	"sort"
	"strings"

	"github.com/go-mice/mice-framework/core/config/internal/loader"
)

// resolvedSettings must run while the loader mutex is held.
func (l *Loader) resolvedSettings(prefix string) map[string]any {
	root := make(map[string]any)
	keys := l.v.AllKeys()
	sort.Strings(keys)
	for _, key := range keys {
		insertResolved(root, key, l.v.Get(key))
	}
	return nestedSettings(root, prefix)
}

func insertResolved(root map[string]any, key string, value any) {
	if value == nil {
		return
	}
	if m, ok := value.(map[string]any); ok {
		flat := make(map[string]any)
		loader.FlattenMap(key, m, flat)
		for k, v := range flat {
			if v != nil {
				insertNestedKey(root, k, v)
			}
		}
		return
	}
	insertNestedKey(root, key, value)
}

func nestedSettings(root map[string]any, prefix string) map[string]any {
	if prefix == "" {
		return root
	}
	curr := root
	for _, seg := range strings.Split(prefix, ".") {
		next, ok := curr[seg]
		if !ok {
			return map[string]any{}
		}
		nextMap, ok := next.(map[string]any)
		if !ok {
			return map[string]any{}
		}
		curr = nextMap
	}
	return curr
}

func insertNestedKey(root map[string]any, dottedKey string, value any) {
	parts := strings.Split(strings.ToLower(dottedKey), ".")
	curr := root
	for i := 0; i < len(parts)-1; i++ {
		part := parts[i]
		next, exists := curr[part]
		if !exists {
			child := make(map[string]any)
			curr[part] = child
			curr = child
			continue
		}
		child, ok := next.(map[string]any)
		if !ok {
			child = make(map[string]any)
			curr[part] = child
		}
		curr = child
	}
	curr[parts[len(parts)-1]] = value
}

func collectStructKeys(prefix string, t reflect.Type) []string {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t.Kind() != reflect.Struct {
		return nil
	}
	var keys []string
	for i := 0; i < t.NumField(); i++ {
		keys = append(keys, collectFieldKeys(prefix, t.Field(i))...)
	}
	return keys
}

func collectFieldKeys(prefix string, field reflect.StructField) []string {
	if !field.IsExported() || field.Tag.Get("mapstructure") == "-" {
		return nil
	}
	name, squash := parseMapstructureTag(field, field.Tag.Get("mapstructure"))
	ft := field.Type
	for ft.Kind() == reflect.Pointer {
		ft = ft.Elem()
	}
	if squash {
		return collectStructKeys(prefix, ft)
	}
	fullKey := strings.ToLower(name)
	if prefix != "" {
		fullKey = prefix + "." + fullKey
	}
	if ft.Kind() == reflect.Struct && !isLeafStruct(ft) {
		return collectStructKeys(fullKey, ft)
	}
	return []string{fullKey}
}

func parseMapstructureTag(field reflect.StructField, tag string) (string, bool) {
	if tag == "" {
		if field.Anonymous {
			return "", true
		}
		return strings.ToLower(field.Name), false
	}
	parts := strings.Split(tag, ",")
	name := parts[0]
	squash := false
	for _, opt := range parts[1:] {
		if opt == "squash" {
			squash = true
		}
	}
	if name == "" && !squash {
		name = strings.ToLower(field.Name)
	}
	return name, squash
}

var textUnmarshalerType = reflect.TypeOf((*interface{ UnmarshalText([]byte) error })(nil)).Elem()

func isLeafStruct(t reflect.Type) bool {
	if t.PkgPath() == "time" && t.Name() == "Time" {
		return true
	}
	return t.Implements(textUnmarshalerType) || reflect.PointerTo(t).Implements(textUnmarshalerType)
}
