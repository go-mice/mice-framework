// Package version contains the framework version used in startup output.
package version

// Version is overridden at build time with -ldflags; local builds default to dev-mode.
var Version = "dev-mode"
