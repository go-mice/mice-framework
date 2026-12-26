package ping

import (
	"context"

	"github.com/go-mice/mice-framework/core/module/logger"
	appconfig "github.com/go-mice/mice-framework/examples/rest-gin/internal/config"
)

type Service struct {
	cfg    *appconfig.Config
	logger logger.Logger
}

func NewService(cfg *appconfig.Config, log logger.Logger) (*Service, error) {
	return &Service{cfg: cfg, logger: log}, nil
}

func (s *Service) Ping(ctx context.Context) Response {
	s.logger.Debug(ctx, "building ping response")
	return Response{
		App:     s.cfg.App.Name,
		Env:     s.cfg.App.Env,
		Message: s.cfg.Greeting.Message,
	}
}
