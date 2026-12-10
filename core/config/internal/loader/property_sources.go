package loader

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/spf13/viper"

	"github.com/go-mice/mice-framework/core/module/propertysource"
)

func loadPropertySources(ctx context.Context, v *viper.Viper, timeout time.Duration, sources []propertysource.PropertySource) ([]string, error) {
	ordered := sortPropertySources(sources)
	for i := 1; i < len(ordered); i++ {
		if ordered[i-1].Name() == ordered[i].Name() && sourcePriority(ordered[i-1]) == sourcePriority(ordered[i]) {
			return nil, fmt.Errorf("config: duplicate property source %q with priority %d", ordered[i].Name(), sourcePriority(ordered[i]))
		}
	}
	loadCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	applied := make([]string, 0, len(ordered))
	for _, source := range ordered {
		props, err := source.Load(loadCtx)
		if err != nil {
			return nil, fmt.Errorf("config: load property source %q: %w", source.Name(), err)
		}
		flat := make(map[string]any)
		FlattenMap("", props, flat)
		for key, value := range flat {
			v.Set(key, value)
		}
		applied = append(applied, source.Name())
	}
	return applied, nil
}

func sortPropertySources(sources []propertysource.PropertySource) []propertysource.PropertySource {
	ordered := make([]propertysource.PropertySource, 0, len(sources))
	for _, source := range sources {
		if source != nil {
			ordered = append(ordered, source)
		}
	}
	sort.SliceStable(ordered, func(i, j int) bool {
		pi, pj := sourcePriority(ordered[i]), sourcePriority(ordered[j])
		if pi != pj {
			return pi < pj
		}
		return ordered[i].Name() < ordered[j].Name()
	})
	return ordered
}

func sourcePriority(source propertysource.PropertySource) int {
	if p, ok := source.(propertysource.PrioritizedPropertySource); ok {
		return p.Priority()
	}
	return 0
}
