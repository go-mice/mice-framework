package logger

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"syscall"
	"time"

	"go.uber.org/fx"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"golang.org/x/term"

	"github.com/go-mice/mice-framework/core/config"
)

const defaultTimeLayout = "2006-01-02T15:04:05.000Z0700"

var Module = fx.Module("logger", fx.Provide(NewFx), fx.Invoke(func(Logger) {}))

func Build(cfg *config.AppConfig) (Logger, error) {
	return buildWithEnv(cfg, stdoutIsTTY, os.LookupEnv)
}

func buildWithEnv(cfg *config.AppConfig, isTTY func() bool, lookupEnv func(string) (string, bool)) (Logger, error) {
	zapCfg, timeLayout, colorize, err := newZapConfig(cfg, isTTY, lookupEnv)
	if err != nil {
		return nil, err
	}
	rules, err := blacklistRules(cfg.Log.Blacklist)
	if err != nil {
		return nil, err
	}
	if cfg.Log.Masking.Enabled != nil && !*cfg.Log.Masking.Enabled {
		rules = nil
	}
	log, err := buildFromZapConfigWithRules(zapCfg, timeLayout, colorize, rules)
	if err != nil {
		return nil, err
	}
	return wrapZap(log), nil
}

func buildFromZapConfig(zapCfg zap.Config, timeLayout string, colorize bool) (*zap.Logger, error) {
	return buildFromZapConfigWithRules(zapCfg, timeLayout, colorize, nil)
}

func buildFromZapConfigWithRules(zapCfg zap.Config, timeLayout string, colorize bool, rules map[string]bool) (*zap.Logger, error) {
	if zapCfg.Encoding != "console" && len(rules) == 0 {
		return zapCfg.Build(zap.AddStacktrace(zap.ErrorLevel))
	}

	sink, closeOut, err := zap.Open(zapCfg.OutputPaths...)
	if err != nil {
		return nil, err
	}
	errSink, _, err := zap.Open(zapCfg.ErrorOutputPaths...)
	if err != nil {
		closeOut()
		return nil, err
	}

	var enc zapcore.Encoder
	if zapCfg.Encoding == "console" {
		enc = newConsoleContextEncoder(zapCfg.EncoderConfig, timeLayout, colorize)
	} else {
		enc = zapcore.NewJSONEncoder(zapCfg.EncoderConfig)
	}
	if len(rules) > 0 {
		suppressed := false
		enc = &maskEncoder{maskObject: maskObject{enc, rules, &suppressed}, encoder: enc}
	}
	core := zapcore.NewCore(enc, sink, zapCfg.Level)
	if zapCfg.Sampling != nil {
		core = zapcore.NewSamplerWithOptions(core, time.Second, zapCfg.Sampling.Initial, zapCfg.Sampling.Thereafter)
	}

	opts := []zap.Option{
		zap.ErrorOutput(errSink),
		zap.AddStacktrace(zap.ErrorLevel),
	}
	if !zapCfg.DisableCaller {
		opts = append(opts, zap.AddCaller())
	}
	if zapCfg.Development {
		opts = append(opts, zap.Development())
	}

	return zap.New(core, opts...), nil
}

func newZapConfig(cfg *config.AppConfig, isTTY func() bool, lookupEnv func(string) (string, bool)) (zap.Config, string, bool, error) {
	if cfg == nil {
		return zap.Config{}, "", false, errors.New("logger: app config must not be nil")
	}

	level, err := zapcore.ParseLevel(strings.ToLower(strings.TrimSpace(cfg.Log.Level)))
	if err != nil {
		return zap.Config{}, "", false, fmt.Errorf("logger: invalid log level %q: %w", cfg.Log.Level, err)
	}

	format := strings.ToLower(strings.TrimSpace(cfg.Log.Format))
	timeLayout := resolveTimeLayout(cfg.Log.Date.Format)
	timeEncoder := zapcore.TimeEncoderOfLayout(timeLayout)

	var zapCfg zap.Config
	colorize := false
	switch format {
	case "json":
		zapCfg = zap.NewProductionConfig()
		zapCfg.Encoding = "json"
		zapCfg.EncoderConfig.TimeKey = "timestamp"
		zapCfg.EncoderConfig.EncodeTime = timeEncoder
	case "console":
		zapCfg = zap.NewDevelopmentConfig()
		zapCfg.Encoding = "console"
		zapCfg.EncoderConfig.EncodeTime = timeEncoder
		colorize = shouldColorize(format, cfg.Log.Color, isTTY, lookupEnv)
		if colorize {
			zapCfg.EncoderConfig.EncodeLevel = zapcore.CapitalColorLevelEncoder
		} else {
			zapCfg.EncoderConfig.EncodeLevel = zapcore.CapitalLevelEncoder
		}
	default:
		return zap.Config{}, "", false, fmt.Errorf("logger: unsupported log format %q (expected \"json\" or \"console\")", cfg.Log.Format)
	}

	zapCfg.Level = zap.NewAtomicLevelAt(level)
	return zapCfg, timeLayout, colorize, nil
}

func resolveTimeLayout(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return defaultTimeLayout
	}
	switch strings.ToLower(trimmed) {
	case "iso8601":
		return defaultTimeLayout
	case "rfc3339":
		return time.RFC3339
	case "rfc3339nano":
		return time.RFC3339Nano
	case "time":
		return "15:04:05.000"
	default:
		return trimmed
	}
}

func shouldColorize(format string, colorCfg *bool, isTTY func() bool, lookupEnv func(string) (string, bool)) bool {
	if format != "console" {
		return false
	}
	if lookupEnv != nil {
		if val, ok := lookupEnv("NO_COLOR"); ok && val != "" {
			return false
		}
	}
	if colorCfg != nil {
		return *colorCfg
	}
	if isTTY != nil {
		return isTTY()
	}
	return false
}

func stdoutIsTTY() bool {
	return term.IsTerminal(int(os.Stdout.Fd()))
}

func NewFx(lc fx.Lifecycle, cfg *config.AppConfig) (Logger, error) {
	log, err := Build(cfg)
	if err != nil {
		return nil, err
	}

	registerSync(lc, log)
	return log, nil
}

func registerSync(lc fx.Lifecycle, log Logger) {
	lc.Append(fx.Hook{
		OnStop: func(context.Context) error {
			if err := log.Sync(); err != nil && !isBenignSyncError(err) {
				return err
			}
			return nil
		},
	})
}

func isBenignSyncError(err error) bool {
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		errs := joined.Unwrap()
		if len(errs) == 0 {
			return false
		}
		for _, child := range errs {
			if !isBenignSyncError(child) {
				return false
			}
		}
		return true
	}
	if child := errors.Unwrap(err); child != nil {
		return isBenignSyncError(child)
	}
	return errors.Is(err, syscall.ENOTTY) ||
		errors.Is(err, syscall.EINVAL) ||
		errors.Is(err, syscall.EBADF)
}
