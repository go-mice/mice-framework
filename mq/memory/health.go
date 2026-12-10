package mqmemory

import (
	"context"
	"errors"

	"github.com/go-mice/mice-framework/core/module/health"
)

type HealthChecker struct {
	broker *Broker
}

func NewHealthChecker(broker *Broker) *HealthChecker {
	return &HealthChecker{broker: broker}
}

func (h *HealthChecker) Name() string {
	return "memory-mq"
}

func (h *HealthChecker) Check(_ context.Context) error {
	if !h.broker.Healthy() {
		return errors.New("memory mq broker is closed")
	}
	return nil
}

var _ health.HealthChecker = (*HealthChecker)(nil)
