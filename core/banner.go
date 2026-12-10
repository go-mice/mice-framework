package core

import (
	"io"

	"github.com/go-mice/mice-framework/core/config"
	"github.com/go-mice/mice-framework/core/module/logger"
)

func ShouldPrintBanner(cfg *config.AppConfig) bool {
	return logger.ShouldPrintBanner(cfg)
}

func PrintBanner(w io.Writer, cfg *config.AppConfig, profile string) {
	logger.PrintBanner(w, cfg, profile)
}
