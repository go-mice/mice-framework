// Package version contains the framework version used in startup output.
package version

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"runtime/debug"
	"strings"
)

const modulePath = "github.com/go-mice/mice-framework/core"

var semverPattern = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?$`)

// Version is the resolved framework version and can be overridden with -ldflags.
var Version string

func init() {
	info, _ := debug.ReadBuildInfo()
	_, source, _, _ := runtime.Caller(0)
	var err error
	Version, err = resolveVersion(Version, info, source)
	if err != nil {
		fmt.Fprintln(os.Stderr, "mice-core:", err)
	}
}

func resolveVersion(injected string, info *debug.BuildInfo, source string) (string, error) {
	if injected != "" {
		return injected, nil
	}
	if info != nil {
		if info.Main.Path == modulePath {
			return resolveModuleVersion(&info.Main, source)
		}
		for _, dependency := range info.Deps {
			if dependency.Path == modulePath {
				return resolveModuleVersion(dependency, source)
			}
		}
	}
	return localVersion(source)
}

func resolveModuleVersion(module *debug.Module, source string) (string, error) {
	if module.Replace != nil {
		if module.Replace.Version == "" || module.Replace.Version == "(devel)" {
			return localVersion(source)
		}
		return moduleVersion(module), nil
	}
	if module.Version == "" || module.Version == "(devel)" {
		return localVersion(source)
	}
	return moduleVersion(module), nil
}

func localVersion(source string) (string, error) {
	versionDir := filepath.Dir(source)
	coreDir := filepath.Dir(versionDir)
	if !filepath.IsAbs(source) || filepath.Base(source) != "version.go" ||
		filepath.Base(versionDir) != "version" || filepath.Base(coreDir) != "core" {
		return "dev-mode", nil
	}
	root := filepath.Dir(coreDir)
	marker := filepath.Join(root, ".github", "scripts", "version-tag.sh")
	if _, err := os.Stat(marker); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "dev-mode", nil
		}
		return "dev-mode", fmt.Errorf("cannot identify local framework checkout: %w", err)
	}
	path := filepath.Join(root, "VERSION")
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "dev-mode", nil
	}
	if err != nil {
		return "dev-mode", fmt.Errorf("cannot read framework VERSION: %w", err)
	}
	value := strings.TrimSuffix(strings.TrimSuffix(string(data), "\n"), "\r")
	if !validVersion(value) {
		return "dev-mode", fmt.Errorf("framework VERSION contains an invalid SemVer version")
	}
	return value, nil
}

func validVersion(value string) bool {
	if !semverPattern.MatchString(value) {
		return false
	}
	_, prerelease, hasPrerelease := strings.Cut(value, "-")
	if !hasPrerelease {
		return true
	}
	for _, identifier := range strings.Split(prerelease, ".") {
		if len(identifier) > 1 && identifier[0] == '0' && strings.Trim(identifier, "0123456789") == "" {
			return false
		}
	}
	return true
}

func moduleVersion(module *debug.Module) string {
	if module.Replace != nil {
		if module.Replace.Path != modulePath {
			return "dev-mode"
		}
		module = module.Replace
	}
	if !strings.HasPrefix(module.Version, "v") {
		return "dev-mode"
	}
	return strings.TrimPrefix(module.Version, "v")
}
