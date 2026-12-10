package propertysource

import "context"

type PropertySource interface {
	Name() string
	Load(ctx context.Context) (map[string]any, error)
}

type PrioritizedPropertySource interface {
	PropertySource
	Priority() int
}
