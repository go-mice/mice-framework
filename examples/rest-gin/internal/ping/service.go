package ping

import (
	"context"
	"errors"

	"github.com/go-mice/mice-framework/core/module/logger"
	appconfig "github.com/go-mice/mice-framework/examples/rest-gin/internal/config"
)

// Service contains the use case without depending on HTTP or framework contracts.
type Service struct {
	cfg    *appconfig.Config
	logger logger.Logger
}

type Response struct {
	App, Env, Message string
}

func NewService(cfg *appconfig.Config, log logger.Logger) (*Service, error) {
	if cfg.Greeting == nil {
		return nil, errors.New("ping: greeting configuration is required")
	}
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
