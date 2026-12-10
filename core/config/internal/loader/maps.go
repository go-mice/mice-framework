package loader

import (
	"fmt"
	"strings"
)

func FlattenMap(prefix string, src map[string]any, dst map[string]any) {
	for rawKey, val := range src {
		key := strings.ToLower(strings.Trim(strings.TrimSpace(rawKey), "."))
		if key == "" {
			continue
		}
		if prefix != "" {
			key = prefix + "." + key
		}
		flattenValue(key, val, dst)
	}
}

func flattenValue(key string, value any, dst map[string]any) {
	switch typed := value.(type) {
	case map[string]any:
		if len(typed) == 0 {
			dst[key] = typed
		} else {
			FlattenMap(key, typed, dst)
		}
	case map[any]any:
		converted := make(map[string]any, len(typed))
		for mk, mv := range typed {
			converted[fmt.Sprint(mk)] = mv
		}
		FlattenMap(key, converted, dst)
	default:
		dst[key] = value
	}
}
