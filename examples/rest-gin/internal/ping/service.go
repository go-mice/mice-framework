package ping

import (
	"context"

	"go.uber.org/zap"

	"github.com/go-mice/mice-framework/core/config"
	"github.com/go-mice/mice-framework/core/module/logger"
)

type GreetingConfig struct {
	Message string `mapstructure:"message" validate:"required"`
}

// Service contains the use case without depending on HTTP or framework contracts.
type Service struct {
	app, env, message string
	logger            *zap.Logger
}

type Response struct {
	App, Env, Message string
}

func NewService(appCfg *config.AppConfig, greetingCfg GreetingConfig, log *zap.Logger) *Service {
	return &Service{app: appCfg.Name, env: appCfg.Env, message: greetingCfg.Message, logger: log}
}

func (s *Service) Ping(ctx context.Context) Response {
	logger.FromContext(ctx, s.logger).Debug("building ping response")
	return Response{App: s.app, Env: s.env, Message: s.message}
}
