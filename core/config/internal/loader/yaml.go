package loader

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/viper"
)

func configDir(dir, baseName string, explicit bool) (string, error) {
	if explicit {
		return dir, nil
	}
	_, exists, err := resolveYAMLFile(dir, baseName)
	if err != nil || exists {
		return dir, err
	}
	_, exists, err = resolveYAMLFile("config", baseName)
	if err != nil {
		return "", err
	}
	if exists {
		return "config", nil
	}
	return dir, nil
}

func loadYAML(v *viper.Viper, dir, baseName, profile string) error {
	path, exists, err := resolveYAMLFile(dir, baseName)
	if err != nil {
		return err
	}
	if exists {
		v.SetConfigFile(path)
		if err := v.ReadInConfig(); err != nil {
			return fmt.Errorf("config: read base file %q: %w", path, err)
		}
	}
	if profile == "" {
		return nil
	}
	path, exists, err = resolveYAMLFile(dir, fmt.Sprintf("%s-%s", baseName, profile))
	if err != nil {
		return err
	}
	if exists {
		v.SetConfigFile(path)
		if err := v.MergeInConfig(); err != nil {
			return fmt.Errorf("config: merge profile file %q: %w", path, err)
		}
	}
	return nil
}

func resolveYAMLFile(dir, baseName string) (string, bool, error) {
	for _, ext := range []string{".yaml", ".yml"} {
		candidate := filepath.Join(dir, baseName+ext)
		info, err := os.Stat(candidate)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return "", false, fmt.Errorf("config: stat %q: %w", candidate, err)
		}
		if !info.IsDir() {
			return candidate, true, nil
		}
	}
	return "", false, nil
}
