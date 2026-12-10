package logger

import (
	"fmt"
	"io"
	"os"
	"runtime"
	"runtime/debug"
	"strings"

	"github.com/go-mice/mice-framework/core/config"
	"github.com/go-mice/mice-framework/core/version"
)

const (
	ansiMatrixGreen = "\x1b[1;32m"
	ansiDim         = "\x1b[2m"
	ansiReset       = "\x1b[0m"
)

type bannerLine struct {
	rat  string
	logo string
}

var bannerLines = []bannerLine{
	{rat: "          _                       __"},
	{rat: "        /   \\                  /      \\"},
	{rat: "       '      \\              /          \\       ", logo: "____  ___        __  __ ___ ____ _____"},
	{rat: "      |       |Oo          o|            |     ", logo: "/ ___|/ _ \\      |  \\/  |_ _/ ___| ____|"},
	{rat: "      `    \\  |OOOo......oOO|   /        |    ", logo: "| |  _| | | |_____| |\\/| || | |   |  _|"},
	{rat: "       `    \\\\OOOOOOOOOOOOOOO\\//        /     ", logo: "| |_| | |_| |_____| |  | || | |___| |___"},
	{rat: "         \\ _o\\OOOOOOOOOOOOOOOO//. ___ /        ", logo: "\\____|\\___/      |_|  |_|___\\____|_____|"},
	{rat: "          OOOOOOOOOOOOOOOOOOOOOOOo."},
	{rat: "          OO'* `OOOOOOOOOO'*  `OOOOO"},
	{rat: "          OO.   OOOOOOOOO'    .OOOOO"},
	{rat: "          `OOOooOOOOOOOOOooooOOOOOO'"},
	{rat: "            \"OOOOOOOOOOOOOOOOOOOO\""},
	{rat: "              `OOOOOOOOOOOOOOOO\""},
	{rat: "                 `(____)/\""},
}

func ShouldPrintBanner(cfg *config.AppConfig) bool {
	if cfg == nil || !cfg.Banner.Enabled {
		return false
	}
	return strings.ToLower(strings.TrimSpace(cfg.Log.Format)) != "json"
}

func PrintBanner(w io.Writer, cfg *config.AppConfig, profile string) {
	printBannerWithEnv(w, cfg, profile, stdoutIsTTY, os.LookupEnv)
}

func printBannerWithEnv(w io.Writer, cfg *config.AppConfig, profile string, isTTY func() bool, lookupEnv func(string) (string, bool)) {
	if w == nil || !ShouldPrintBanner(cfg) {
		return
	}

	format := strings.ToLower(strings.TrimSpace(cfg.Log.Format))
	colorize := shouldColorize(format, cfg.Log.Color, isTTY, lookupEnv)

	var b strings.Builder
	for _, line := range bannerLines {
		b.WriteString(line.rat)
		if line.logo != "" {
			if colorize {
				b.WriteString(ansiMatrixGreen)
				b.WriteString(line.logo)
				b.WriteString(ansiReset)
			} else {
				b.WriteString(line.logo)
			}
		}
		b.WriteByte('\n')
	}

	meta := []string{"app: " + cfg.Name}
	if cfg.Env != "" {
		meta = append(meta, "env: "+cfg.Env)
	}
	if cfg.Version != "" {
		meta = append(meta, "version: "+cfg.Version)
	}
	if profile != "" {
		meta = append(meta, "profile: "+profile)
	}

	metaText := "(" + strings.Join(meta, " | ") + ")"
	info, ok := debug.ReadBuildInfo()
	if !ok {
		info = nil
	}
	bannerTitle := fmt.Sprintf(":: go %s :-: go-mice %s ::", buildGoVersion(info), version.Version)

	b.WriteByte(' ')
	if colorize {
		b.WriteString(ansiMatrixGreen)
		b.WriteString(bannerTitle)
		b.WriteString(ansiReset)
		b.WriteString("  ")
		b.WriteString(ansiDim)
		b.WriteString(metaText)
		b.WriteString(ansiReset)
	} else {
		b.WriteString(bannerTitle)
		b.WriteString("  ")
		b.WriteString(metaText)
	}
	b.WriteString("\n\n")

	_, _ = fmt.Fprint(w, b.String())
}

func buildGoVersion(info *debug.BuildInfo) string {
	if info != nil && info.GoVersion != "" {
		return strings.TrimPrefix(info.GoVersion, "go")
	}
	return strings.TrimPrefix(runtime.Version(), "go")
}
