package loader

import (
	"reflect"
	"testing"
)

func TestFlattenMapPreservesNestedValues(t *testing.T) {
	input := map[string]any{
		" Outer ": map[string]any{
			" Name ": "value",
			"empty":  map[string]any{},
			"skip":   map[any]any{},
			"items":  []any{1, 2},
			"nested": map[any]any{"key": "other"},
		},
		".": "ignored",
	}
	got := make(map[string]any)
	FlattenMap("root", input, got)
	want := map[string]any{
		"root.outer.name":       "value",
		"root.outer.empty":      map[string]any{},
		"root.outer.items":      []any{1, 2},
		"root.outer.nested.key": "other",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}
