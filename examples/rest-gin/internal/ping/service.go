package ping

import (
	"context"

	"go.uber.org/zap"

	"github.com/go-mice/mice-framework/core/module/logger"
)

// Service contains the use case without depending on HTTP or framework contracts.
type Service struct {
	app, env, message string
	logger            *zap.Logger
}

type Response struct {
	App, Env, Message string
}

func (s *Service) Ping(ctx context.Context) Response {
	logger.FromContext(ctx, s.logger).Debug("building ping response")
	return Response{App: s.app, Env: s.env, Message: s.message}
}
