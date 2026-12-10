package mqrabbitmq

import (
	"context"
	"errors"

	"github.com/go-mice/mice-framework/core/module/health"
)

type HealthChecker struct {
	engine *Engine
}

func NewHealthChecker(engine *Engine) *HealthChecker {
	return &HealthChecker{engine: engine}
}

func (h *HealthChecker) Name() string {
	return "rabbitmq"
}

func (h *HealthChecker) Check(_ context.Context) error {
	if !h.engine.isConnected() {
		return errors.New("rabbitmq connection is not open")
	}
	return nil
}

var _ health.HealthChecker = (*HealthChecker)(nil)
