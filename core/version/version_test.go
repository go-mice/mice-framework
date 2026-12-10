package version

import (
	"os"
	"path/filepath"
	"runtime/debug"
	"testing"
)

func TestResolveVersion(t *testing.T) {
	tests := []struct {
		name     string
		injected string
		info     *debug.BuildInfo
		want     string
	}{
		{"missing build info", "", nil, "dev-mode"},
		{"unrelated module", "", &debug.BuildInfo{Main: debug.Module{Path: "example.com/app", Version: "v2.0.0"}}, "dev-mode"},
		{"main module", "", &debug.BuildInfo{Main: debug.Module{Path: modulePath, Version: "v0.1.0-alpha.2"}}, "0.1.0-alpha.2"},
		{"dependency", "", &debug.BuildInfo{Deps: []*debug.Module{{Path: modulePath, Version: "v0.1.0-alpha.2"}}}, "0.1.0-alpha.2"},
		{"local module", "", &debug.BuildInfo{Deps: []*debug.Module{{Path: modulePath, Version: "(devel)"}}}, "dev-mode"},
		{"local replacement", "", &debug.BuildInfo{Deps: []*debug.Module{{Path: modulePath, Version: "v0.1.0-alpha.2", Replace: &debug.Module{Path: "../core"}}}}, "dev-mode"},
		{"different module replacement", "", &debug.BuildInfo{Deps: []*debug.Module{{Path: modulePath, Version: "v0.1.0-alpha.2", Replace: &debug.Module{Path: "example.com/fork", Version: "v1.0.0"}}}}, "dev-mode"},
		{"version replacement", "", &debug.BuildInfo{Deps: []*debug.Module{{Path: modulePath, Version: "v0.1.0-alpha.2", Replace: &debug.Module{Path: modulePath, Version: "v0.2.0"}}}}, "0.2.0"},
		{"injected version", "2.3.4", &debug.BuildInfo{Deps: []*debug.Module{{Path: modulePath, Version: "v0.1.0-alpha.2"}}}, "2.3.4"},
		{"injected dev mode", "dev-mode", &debug.BuildInfo{Deps: []*debug.Module{{Path: modulePath, Version: "v0.1.0-alpha.2"}}}, "dev-mode"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := resolveVersion(tt.injected, tt.info, "")
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("resolveVersion() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestLocalVersion(t *testing.T) {
	root := t.TempDir()
	marker := filepath.Join(root, ".github", "scripts", "version-tag.sh")
	if err := os.MkdirAll(filepath.Dir(marker), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(marker, []byte("#!/bin/sh\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "VERSION")
	if err := os.WriteFile(path, []byte("1.2.3-rc.1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(root, "core", "version", "version.go")
	local := &debug.BuildInfo{Deps: []*debug.Module{{Path: modulePath, Version: "(devel)"}}}
	replacement := &debug.BuildInfo{Deps: []*debug.Module{{Path: modulePath, Version: "v0.1.0", Replace: &debug.Module{Path: "../core"}}}}
	develReplacement := &debug.BuildInfo{Deps: []*debug.Module{{Path: modulePath, Version: "v0.1.0", Replace: &debug.Module{Path: "../core", Version: "(devel)"}}}}
	published := &debug.BuildInfo{Deps: []*debug.Module{{Path: modulePath, Version: "v2.3.4"}}}
	fork := &debug.BuildInfo{Deps: []*debug.Module{{Path: modulePath, Version: "v0.1.0", Replace: &debug.Module{Path: "example.com/fork", Version: "v2.0.0"}}}}
	for _, tt := range []struct {
		name, injected, source, want string
		info                         *debug.BuildInfo
	}{
		{"workspace", "", source, "1.2.3-rc.1", local},
		{"local replacement", "", source, "1.2.3-rc.1", replacement},
		{"development replacement", "", source, "1.2.3-rc.1", develReplacement},
		{"missing build info", "", source, "1.2.3-rc.1", nil},
		{"injected version", "dev-mode", source, "dev-mode", local},
		{"published version", "", source, "2.3.4", published},
		{"published fork", "", source, "dev-mode", fork},
		{"trimmed source path", "", "github.com/go-mice/mice-framework/core/version/version.go", "dev-mode", local},
		{"unrelated source path", "", filepath.Join(root, "other", "version", "version.go"), "dev-mode", local},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := resolveVersion(tt.injected, tt.info, tt.source)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("resolveVersion() = %q, want %q", got, tt.want)
			}
		})
	}
	t.Run("invalid version", func(t *testing.T) {
		for _, invalid := range []string{"", "v1.2.3", " 1.2.3", "1.2.3-01", "1.2.3+build", "1.2.3\n\n"} {
			if err := os.WriteFile(path, []byte(invalid), 0o600); err != nil {
				t.Fatal(err)
			}
			got, err := resolveVersion("", local, source)
			if err == nil || got != "dev-mode" {
				t.Errorf("version %q: got %q, error %v", invalid, got, err)
			}
		}
	})
	t.Run("missing version", func(t *testing.T) {
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		got, err := resolveVersion("", local, source)
		if err != nil || got != "dev-mode" {
			t.Errorf("got %q, error %v", got, err)
		}
	})
	t.Run("read error", func(t *testing.T) {
		if err := os.Mkdir(path, 0o700); err != nil {
			t.Fatal(err)
		}
		got, err := resolveVersion("", local, source)
		if err == nil || got != "dev-mode" {
			t.Errorf("got %q, error %v", got, err)
		}
	})
	t.Run("no checkout marker", func(t *testing.T) {
		if err := os.Remove(marker); err != nil {
			t.Fatal(err)
		}
		got, err := resolveVersion("", local, source)
		if err != nil || got != "dev-mode" {
			t.Errorf("got %q, error %v", got, err)
		}
	})
}
